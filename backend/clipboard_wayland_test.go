// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/binary"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

// TestWaylandClipboardSocketpair exercises the full Wayland wire framing,
// global binding, multi-MIME set/send, external offer receive, and cancelled
// ownership handoff over a real AF_UNIX socketpair.
func TestWaylandClipboardSocketpair(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	clientFD, serverFD := fds[0], fds[1]
	defer unix.Close(serverFD)

	serverDone := make(chan struct{})
	go runMockWaylandServer(t, serverFD, serverDone)

	client := newWaylandClipboard()
	client.dialFn = func() (int, error) { return clientFD, nil }
	defer func() {
		client.mu.Lock()
		fd := client.fd
		client.mu.Unlock()
		if fd >= 0 {
			client.closeConn(fd, nil)
		}
		<-serverDone
	}()

	payloads, apiErr := buildClipboardOffer("cut", []string{"/tmp/alpha.txt"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	ok, err := client.set(payloads)
	if err != nil || !ok {
		t.Fatalf("set = %v, %v", ok, err)
	}

	offer, ok, err := client.readOffer()
	if err != nil || !ok || !offer.own {
		t.Fatalf("readOffer own = %+v, %v, %v", offer, ok, err)
	}

	// Next readOffer triggers the mock server to replace selection with an
	// external offer and cancel our source.
	offer, ok, err = client.readOffer()
	if err != nil || !ok || offer.own {
		t.Fatalf("readOffer external = %+v, %v, %v", offer, ok, err)
	}
	res := parseDesktopOffer(offer)
	if !res.HasFiles || res.Mode != "copy" || !reflect.DeepEqual(res.Paths, []string{"/tmp/from-peer.txt"}) {
		t.Fatalf("parsed external offer = %+v", res)
	}
}

func runMockWaylandServer(t *testing.T, fd int, done chan<- struct{}) {
	defer close(done)
	var buf []byte
	tmp := make([]byte, 8192)
	oob := make([]byte, unix.CmsgSpace(8*4))
	var recvFDs []int
	defer func() {
		for _, extra := range recvFDs {
			_ = unix.Close(extra)
		}
	}()

	var regID, mgrID, devID, srcID uint32
	var syncCount int
	const serverOfferID = uint32(0xff000001)

	for {
		n, oobn, _, _, err := unix.Recvmsg(fd, tmp, oob, unix.MSG_CMSG_CLOEXEC)
		if err != nil || n == 0 {
			return
		}
		if oobn > 0 {
			if msgs, perr := unix.ParseSocketControlMessage(oob[:oobn]); perr == nil {
				for _, m := range msgs {
					if r, rerr := unix.ParseUnixRights(&m); rerr == nil {
						recvFDs = append(recvFDs, r...)
					}
				}
			}
		}
		buf = append(buf, tmp[:n]...)
		for len(buf) >= 8 {
			objID := binary.LittleEndian.Uint32(buf[0:4])
			sizeOp := binary.LittleEndian.Uint32(buf[4:8])
			msgSize := int(sizeOp >> 16)
			opcode := uint16(sizeOp & 0xffff)
			if len(buf) < msgSize {
				break
			}
			payload := buf[8:msgSize]
			buf = buf[msgSize:]

			switch {
			case objID == wlDisplayID && opcode == wlDisplayGetRegistry:
				regID = binary.LittleEndian.Uint32(payload[0:4])
				var reply []byte
				reply = append(reply, encodeWL(regID, wlRegistryEventGlobal, uint32(1), "wl_seat", uint32(5))...)
				reply = append(reply, encodeWL(regID, wlRegistryEventGlobal, uint32(2), "ext_data_control_manager_v1", uint32(1))...)
				sendAll(fd, reply, nil)

			case objID == wlDisplayID && opcode == wlDisplaySync:
				cbID := binary.LittleEndian.Uint32(payload[0:4])
				syncCount++
				if syncCount == 5 && srcID != 0 {
					// Cancel client source and advertise an external offer.
					var ev []byte
					ev = append(ev, encodeWL(srcID, dcSourceEventCancelled)...)
					ev = append(ev, encodeWL(devID, dcDeviceEventDataOffer, serverOfferID)...)
					ev = append(ev, encodeWL(serverOfferID, dcOfferEventOffer, mimeURIList)...)
					ev = append(ev, encodeWL(devID, dcDeviceEventSelection, serverOfferID)...)
					ev = append(ev, encodeWL(cbID, wlCallbackEventDone, uint32(0))...)
					sendAll(fd, ev, nil)
				} else {
					sendAll(fd, encodeWL(cbID, wlCallbackEventDone, uint32(0)), nil)
				}

			case objID == regID && opcode == wlRegistryBind:
				name := binary.LittleEndian.Uint32(payload[0:4])
				_, adv, _ := decodeWLString(payload[4:])
				newID := binary.LittleEndian.Uint32(payload[4+adv+4 : 4+adv+8])
				if name == 2 {
					mgrID = newID
				}

			case objID == mgrID && opcode == dcManagerCreateSource:
				srcID = binary.LittleEndian.Uint32(payload[0:4])

			case objID == mgrID && opcode == dcManagerGetDataDevice:
				devID = binary.LittleEndian.Uint32(payload[0:4])

			case objID == devID && opcode == dcDeviceSetSelection:
				// Verify our source answers send requests cleanly.
				var pipeFDs [2]int
				if perr := unix.Pipe2(pipeFDs[:], unix.O_CLOEXEC); perr == nil {
					sendAll(fd, encodeWL(srcID, dcSourceEventSend, mimeURIList), []int{pipeFDs[1]})
					_ = unix.Close(pipeFDs[1])
					got, _ := readFDWithTimeout(pipeFDs[0], 4096, clipboardIOTimeout)
					_ = unix.Close(pipeFDs[0])
					if string(got) != "file:///tmp/alpha.txt\r\n" {
						t.Errorf("source sent %q", string(got))
					}
				}

			case objID == serverOfferID && opcode == dcOfferReceive:
				if len(recvFDs) > 0 {
					wfd := recvFDs[0]
					recvFDs = recvFDs[1:]
					go writeFDWithTimeout(wfd, []byte("file:///tmp/from-peer.txt\r\n"), clipboardIOTimeout)
				}
			}
		}
	}
}

func sendAll(fd int, data []byte, fds []int) {
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	_, _ = unix.SendmsgN(fd, data, oob, nil, 0)
}
