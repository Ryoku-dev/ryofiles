// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	wlDisplayID = uint32(1)

	wlDisplaySync        = uint16(0)
	wlDisplayGetRegistry = uint16(1)
	wlDisplayEventError  = uint16(0)
	wlDisplayEventDelete = uint16(1)

	wlRegistryBind        = uint16(0)
	wlRegistryEventGlobal = uint16(0)

	wlCallbackEventDone = uint16(0)

	// ext_data_control_v1 and zwlr_data_control_unstable_v1 share identical
	// request/event opcodes for manager, device, source, and offer.
	dcManagerCreateSource  = uint16(0)
	dcManagerGetDataDevice = uint16(1)

	dcDeviceSetSelection       = uint16(0)
	dcDeviceEventDataOffer     = uint16(0)
	dcDeviceEventSelection     = uint16(1)
	dcDeviceEventFinished      = uint16(2)
	dcDeviceEventPrimarySelect = uint16(3)

	dcSourceOffer          = uint16(0)
	dcSourceDestroy        = uint16(1)
	dcSourceEventSend      = uint16(0)
	dcSourceEventCancelled = uint16(1)

	dcOfferReceive    = uint16(0)
	dcOfferDestroy    = uint16(1)
	dcOfferEventOffer = uint16(0)

	maxOfferedMIMEs    = 64
	maxOfferedMIMELen  = 256
	clipboardIOTimeout = 1500 * time.Millisecond
)

type waylandGlobal struct {
	name    uint32
	iface   string
	version uint32
}

type waylandOfferState struct {
	id      uint32
	mimes   []string
	inUse   int
	retired bool
}

type waylandClipboard struct {
	dialFn func() (int, error)

	mu             sync.Mutex
	sendMu         sync.Mutex
	fd             int
	connected      bool
	unavailable    bool
	nextID         uint32
	registryID     uint32
	seatID         uint32
	managerID      uint32
	deviceID       uint32
	activeSourceID uint32
	currentOfferID uint32
	globals        []waylandGlobal
	pendingSyncs   map[uint32]chan error
	sources        map[uint32]map[string][]byte
	offers         map[uint32]*waylandOfferState
	primaryOffers  map[uint32]struct{}
}

func newWaylandClipboard() *waylandClipboard {
	return &waylandClipboard{
		fd:            -1,
		dialFn:        dialEnvWayland,
		pendingSyncs:  make(map[uint32]chan error),
		sources:       make(map[uint32]map[string][]byte),
		offers:        make(map[uint32]*waylandOfferState),
		primaryOffers: make(map[uint32]struct{}),
	}
}

func waylandSocketPath() (string, error) {
	display := os.Getenv("WAYLAND_DISPLAY")
	if display == "" || strings.ContainsRune(display, '\x00') {
		return "", errors.New("wayland display unset")
	}
	var sock string
	if filepath.IsAbs(display) {
		sock = filepath.Clean(display)
	} else {
		runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
		if runtimeDir == "" || !filepath.IsAbs(runtimeDir) || strings.ContainsRune(runtimeDir, '\x00') {
			return "", errors.New("unsafe runtime dir")
		}
		dirInfo, err := os.Lstat(runtimeDir)
		if err != nil || !dirInfo.IsDir() {
			return "", errors.New("unsafe runtime dir")
		}
		if stat, ok := dirInfo.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Getuid() {
			return "", errors.New("runtime dir owner mismatch")
		}
		sock = filepath.Join(runtimeDir, display)
	}
	info, err := os.Lstat(sock)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return "", errors.New("wayland socket missing")
	}
	return sock, nil
}

func dialEnvWayland() (int, error) {
	sock, err := waylandSocketPath()
	if err != nil {
		return -1, err
	}
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: sock}); err != nil {
		_ = unix.Shutdown(fd, unix.SHUT_RDWR)
		_ = unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func (c *waylandClipboard) available() bool {
	return c.ensureConnected() == nil
}

func (c *waylandClipboard) ensureConnected() error {
	c.mu.Lock()
	if c.connected {
		c.mu.Unlock()
		return nil
	}
	if c.unavailable {
		c.mu.Unlock()
		return errors.New("clipboard unavailable")
	}
	c.mu.Unlock()

	fd, err := c.dialFn()
	if err != nil {
		return err
	}

	c.mu.Lock()
	if c.connected {
		c.mu.Unlock()
		_ = unix.Shutdown(fd, unix.SHUT_RDWR)
		_ = unix.Close(fd)
		return nil
	}
	c.fd = fd
	c.connected = true
	c.nextID = 2
	c.globals = nil
	c.seatID = 0
	c.managerID = 0
	c.deviceID = 0
	c.activeSourceID = 0
	c.currentOfferID = 0
	c.pendingSyncs = make(map[uint32]chan error)
	c.sources = make(map[uint32]map[string][]byte)
	c.offers = make(map[uint32]*waylandOfferState)
	c.primaryOffers = make(map[uint32]struct{})
	regID := c.allocIDLocked()
	c.registryID = regID
	c.mu.Unlock()

	go c.readLoop(fd)

	if err := c.sendMsg(fd, encodeWL(wlDisplayID, wlDisplayGetRegistry, regID), nil); err != nil {
		c.closeConn(fd, err)
		return err
	}
	if err := c.syncConn(fd); err != nil {
		c.closeConn(fd, err)
		return err
	}

	c.mu.Lock()
	seat, mgr := pickDataControlGlobals(c.globals)
	if seat.name == 0 || mgr.name == 0 {
		c.unavailable = true
		c.mu.Unlock()
		c.closeConn(fd, errors.New("data control unsupported"))
		return errors.New("data control unsupported")
	}
	seatID := c.allocIDLocked()
	mgrID := c.allocIDLocked()
	devID := c.allocIDLocked()
	c.seatID = seatID
	c.managerID = mgrID
	c.deviceID = devID
	c.mu.Unlock()

	var batch []byte
	batch = append(batch, encodeRegistryBind(regID, seat.name, seat.iface, minUint32(seat.version, 1), seatID)...)
	batch = append(batch, encodeRegistryBind(regID, mgr.name, mgr.iface, mgr.version, mgrID)...)
	batch = append(batch, encodeWL(mgrID, dcManagerGetDataDevice, devID, seatID)...)
	if err := c.sendMsg(fd, batch, nil); err != nil {
		c.closeConn(fd, err)
		return err
	}
	if err := c.syncConn(fd); err != nil {
		c.closeConn(fd, err)
		return err
	}
	return nil
}

func pickDataControlGlobals(globals []waylandGlobal) (seat waylandGlobal, mgr waylandGlobal) {
	var zwlr waylandGlobal
	for _, g := range globals {
		switch g.iface {
		case "wl_seat":
			if seat.name == 0 {
				seat = g
			}
		case "ext_data_control_manager_v1":
			mgr = g
			mgr.version = minUint32(g.version, 1)
		case "zwlr_data_control_manager_v1":
			if zwlr.name == 0 {
				zwlr = g
				zwlr.version = minUint32(g.version, 2)
			}
		}
	}
	if mgr.name == 0 {
		mgr = zwlr
	}
	return seat, mgr
}

func (c *waylandClipboard) set(payloads map[string][]byte) (bool, error) {
	if err := c.ensureConnected(); err != nil {
		return false, nil
	}
	c.mu.Lock()
	if !c.connected || c.deviceID == 0 || c.managerID == 0 {
		c.mu.Unlock()
		return false, nil
	}
	fd := c.fd
	mgrID := c.managerID
	devID := c.deviceID
	srcID := c.allocIDLocked()
	copied := make(map[string][]byte, len(payloads))
	for k, v := range payloads {
		buf := make([]byte, len(v))
		copy(buf, v)
		copied[k] = buf
	}
	c.sources[srcID] = copied
	c.activeSourceID = srcID
	c.mu.Unlock()

	var batch []byte
	batch = append(batch, encodeWL(mgrID, dcManagerCreateSource, srcID)...)
	for mime := range copied {
		batch = append(batch, encodeWL(srcID, dcSourceOffer, mime)...)
	}
	batch = append(batch, encodeWL(devID, dcDeviceSetSelection, srcID)...)
	if err := c.sendMsg(fd, batch, nil); err != nil {
		c.closeConn(fd, err)
		return false, err
	}
	if err := c.syncConn(fd); err != nil {
		return false, err
	}
	return true, nil
}

func (c *waylandClipboard) clear() (bool, error) {
	c.mu.Lock()
	if !c.connected || c.deviceID == 0 {
		c.mu.Unlock()
		return false, nil
	}
	fd := c.fd
	devID := c.deviceID
	c.activeSourceID = 0
	c.mu.Unlock()

	if err := c.sendMsg(fd, encodeWL(devID, dcDeviceSetSelection, uint32(0)), nil); err != nil {
		c.closeConn(fd, err)
		return false, err
	}
	if err := c.syncConn(fd); err != nil {
		return false, err
	}
	return true, nil
}

func (c *waylandClipboard) readOffer() (desktopOffer, bool, error) {
	if err := c.ensureConnected(); err != nil {
		return desktopOffer{}, false, nil
	}
	c.mu.Lock()
	fd := c.fd
	c.mu.Unlock()
	if err := c.syncConn(fd); err != nil {
		return desktopOffer{}, false, err
	}

	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return desktopOffer{}, false, nil
	}
	if c.activeSourceID != 0 {
		c.mu.Unlock()
		return desktopOffer{own: true}, true, nil
	}
	offer := c.offers[c.currentOfferID]
	if offer == nil {
		c.mu.Unlock()
		return desktopOffer{}, true, nil
	}
	mimes := append([]string(nil), offer.mimes...)
	offerID := offer.id
	c.mu.Unlock()

	return desktopOffer{
		mimes: mimes,
		readMIME: func(mime string, maxBytes int) ([]byte, error) {
			return c.receiveOffer(fd, offerID, mime, maxBytes)
		},
	}, true, nil
}

func (c *waylandClipboard) receiveOffer(connFD int, offerID uint32, mime string, maxBytes int) ([]byte, error) {
	c.mu.Lock()
	offer := c.offers[offerID]
	if !c.connected || c.fd != connFD || offer == nil {
		c.mu.Unlock()
		return nil, errors.New("offer expired")
	}
	offer.inUse++
	c.mu.Unlock()

	defer c.releaseOffer(connFD, offer)

	var pipeFDs [2]int
	if err := unix.Pipe2(pipeFDs[:], unix.O_CLOEXEC); err != nil {
		return nil, err
	}
	rfd, wfd := pipeFDs[0], pipeFDs[1]
	if err := c.sendMsg(connFD, encodeWL(offerID, dcOfferReceive, mime), []int{wfd}); err != nil {
		_ = unix.Close(wfd)
		_ = unix.Close(rfd)
		return nil, err
	}
	_ = unix.Close(wfd)

	data, err := readFDWithTimeout(rfd, maxBytes, clipboardIOTimeout)
	_ = unix.Close(rfd)
	return data, err
}

func (c *waylandClipboard) releaseOffer(connFD int, offer *waylandOfferState) {
	c.mu.Lock()
	offer.inUse--
	destroy := offer.retired && offer.inUse == 0 && c.connected && c.fd == connFD
	if destroy {
		delete(c.offers, offer.id)
	}
	c.mu.Unlock()
	if destroy {
		_ = c.sendMsg(connFD, encodeWL(offer.id, dcOfferDestroy), nil)
	}
}

func (c *waylandClipboard) allocIDLocked() uint32 {
	id := c.nextID
	c.nextID++
	return id
}

func (c *waylandClipboard) syncConn(fd int) error {
	ch := make(chan error, 1)
	c.mu.Lock()
	if !c.connected || c.fd != fd {
		c.mu.Unlock()
		return errors.New("wayland disconnected")
	}
	cbID := c.allocIDLocked()
	c.pendingSyncs[cbID] = ch
	c.mu.Unlock()

	if err := c.sendMsg(fd, encodeWL(wlDisplayID, wlDisplaySync, cbID), nil); err != nil {
		c.mu.Lock()
		delete(c.pendingSyncs, cbID)
		c.mu.Unlock()
		c.closeConn(fd, err)
		return err
	}

	timer := time.NewTimer(clipboardIOTimeout)
	defer timer.Stop()
	select {
	case err := <-ch:
		return err
	case <-timer.C:
		c.mu.Lock()
		delete(c.pendingSyncs, cbID)
		c.mu.Unlock()
		return errors.New("wayland sync timeout")
	}
}

func (c *waylandClipboard) sendMsg(fd int, data []byte, fds []int) error {
	if len(data) == 0 && len(fds) == 0 {
		return nil
	}
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	offset := 0
	for offset < len(data) {
		n, err := unix.SendmsgN(fd, data[offset:], oob, nil, 0)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return err
		}
		if n == 0 {
			return errors.New("short send")
		}
		offset += n
		oob = nil
	}
	return nil
}

func (c *waylandClipboard) closeConn(fd int, reason error) {
	c.mu.Lock()
	if c.fd != fd {
		c.mu.Unlock()
		return
	}
	c.connected = false
	c.fd = -1
	c.activeSourceID = 0
	c.currentOfferID = 0
	syncs := c.pendingSyncs
	c.pendingSyncs = make(map[uint32]chan error)
	c.sources = make(map[uint32]map[string][]byte)
	c.offers = make(map[uint32]*waylandOfferState)
	c.primaryOffers = make(map[uint32]struct{})
	c.mu.Unlock()

	_ = unix.Shutdown(fd, unix.SHUT_RDWR)
	_ = unix.Close(fd)
	for _, ch := range syncs {
		select {
		case ch <- reason:
		default:
		}
	}
}

func (c *waylandClipboard) readLoop(fd int) {
	var buf []byte
	var fds []int
	tmp := make([]byte, 8192)
	oob := make([]byte, unix.CmsgSpace(16*4))

	defer func() {
		for _, extraFD := range fds {
			_ = unix.Close(extraFD)
		}
	}()

	for {
		n, oobn, _, _, err := unix.Recvmsg(fd, tmp, oob, unix.MSG_CMSG_CLOEXEC)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			c.closeConn(fd, err)
			return
		}
		if n == 0 {
			c.closeConn(fd, errors.New("wayland EOF"))
			return
		}
		if oobn > 0 {
			msgs, parseErr := unix.ParseSocketControlMessage(oob[:oobn])
			if parseErr == nil {
				for _, m := range msgs {
					received, rightsErr := unix.ParseUnixRights(&m)
					if rightsErr == nil {
						fds = append(fds, received...)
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
			if msgSize < 8 || msgSize%4 != 0 || msgSize > 64*1024 {
				c.closeConn(fd, errors.New("malformed wayland frame"))
				return
			}
			if len(buf) < msgSize {
				break
			}
			payload := buf[8:msgSize]
			buf = buf[msgSize:]
			if err := c.handleEvent(fd, objID, opcode, payload, &fds); err != nil {
				c.closeConn(fd, err)
				return
			}
		}
	}
}

func (c *waylandClipboard) handleEvent(fd int, objID uint32, opcode uint16, payload []byte, fds *[]int) error {
	if objID == wlDisplayID {
		switch opcode {
		case wlDisplayEventError:
			return errors.New("wayland display error")
		case wlDisplayEventDelete:
			return nil
		}
		return nil
	}

	c.mu.Lock()
	if objID == c.registryID {
		if opcode == wlRegistryEventGlobal && len(payload) >= 12 {
			name := binary.LittleEndian.Uint32(payload[0:4])
			iface, adv, ok := decodeWLString(payload[4:])
			if ok && 4+adv+4 <= len(payload) {
				ver := binary.LittleEndian.Uint32(payload[4+adv : 8+adv])
				c.globals = append(c.globals, waylandGlobal{name: name, iface: iface, version: ver})
			}
		}
		c.mu.Unlock()
		return nil
	}

	if ch, ok := c.pendingSyncs[objID]; ok && opcode == wlCallbackEventDone {
		delete(c.pendingSyncs, objID)
		c.mu.Unlock()
		select {
		case ch <- nil:
		default:
		}
		return nil
	}

	if objID == c.deviceID {
		switch opcode {
		case dcDeviceEventDataOffer:
			if len(payload) >= 4 {
				offerID := binary.LittleEndian.Uint32(payload[0:4])
				c.offers[offerID] = &waylandOfferState{id: offerID}
			}
			c.mu.Unlock()
		case dcDeviceEventSelection:
			var nextID uint32
			if len(payload) >= 4 {
				nextID = binary.LittleEndian.Uint32(payload[0:4])
			}
			var destroyID uint32
			if prev := c.offers[c.currentOfferID]; prev != nil && prev.id != nextID {
				if prev.inUse == 0 {
					destroyID = prev.id
					delete(c.offers, prev.id)
				} else {
					prev.retired = true
				}
			}
			c.currentOfferID = nextID
			c.mu.Unlock()
			if destroyID != 0 {
				_ = c.sendMsg(fd, encodeWL(destroyID, dcOfferDestroy), nil)
			}
		case dcDeviceEventPrimarySelect:
			var primaryID uint32
			if len(payload) >= 4 {
				primaryID = binary.LittleEndian.Uint32(payload[0:4])
			}
			if primaryID != 0 {
				delete(c.offers, primaryID)
			}
			c.mu.Unlock()
			if primaryID != 0 {
				_ = c.sendMsg(fd, encodeWL(primaryID, dcOfferDestroy), nil)
			}
		case dcDeviceEventFinished:
			c.mu.Unlock()
			return errors.New("data control device finished")
		default:
			c.mu.Unlock()
		}
		return nil
	}

	if offer, ok := c.offers[objID]; ok {
		if opcode == dcOfferEventOffer {
			mime, _, okStr := decodeWLString(payload)
			if okStr && len(mime) <= maxOfferedMIMELen && len(offer.mimes) < maxOfferedMIMEs {
				offer.mimes = append(offer.mimes, mime)
			}
		}
		c.mu.Unlock()
		return nil
	}

	if payloads, ok := c.sources[objID]; ok {
		switch opcode {
		case dcSourceEventSend:
			mime, _, okStr := decodeWLString(payload)
			var sendFD = -1
			if len(*fds) > 0 {
				sendFD = (*fds)[0]
				*fds = (*fds)[1:]
			}
			var data []byte
			if okStr {
				data = payloads[mime]
			}
			c.mu.Unlock()
			if sendFD >= 0 {
				go writeFDWithTimeout(sendFD, data, clipboardIOTimeout)
			}
			return nil
		case dcSourceEventCancelled:
			delete(c.sources, objID)
			if c.activeSourceID == objID {
				c.activeSourceID = 0
			}
			c.mu.Unlock()
			_ = c.sendMsg(fd, encodeWL(objID, dcSourceDestroy), nil)
			return nil
		}
	}

	c.mu.Unlock()
	return nil
}

func writeFDWithTimeout(fd int, data []byte, timeout time.Duration) {
	defer unix.Close(fd)
	if len(data) == 0 {
		return
	}
	_ = unix.SetNonblock(fd, true)
	deadline := time.Now().Add(timeout)
	offset := 0
	for offset < len(data) {
		n, err := unix.Write(fd, data[offset:])
		if n > 0 {
			offset += n
			continue
		}
		if err != nil && !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			return
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return
		}
		ms := int(rem.Milliseconds())
		if ms < 1 {
			ms = 1
		}
		pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}
		if _, perr := unix.Poll(pfd, ms); perr != nil && !errors.Is(perr, unix.EINTR) {
			return
		}
	}
}

func readFDWithTimeout(fd int, maxBytes int, timeout time.Duration) ([]byte, error) {
	_ = unix.SetNonblock(fd, true)
	deadline := time.Now().Add(timeout)
	var out []byte
	buf := make([]byte, 8192)
	for {
		n, err := unix.Read(fd, buf)
		if n > 0 {
			out = append(out, buf[:n]...)
			if len(out) >= maxBytes {
				return out[:maxBytes], nil
			}
			continue
		}
		if err == nil {
			return out, nil
		}
		if !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			return nil, err
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return nil, errors.New("clipboard read timeout")
		}
		ms := int(rem.Milliseconds())
		if ms < 1 {
			ms = 1
		}
		pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		ready, perr := unix.Poll(pfd, ms)
		if perr != nil {
			if errors.Is(perr, unix.EINTR) {
				continue
			}
			return nil, perr
		}
		if ready == 0 {
			return nil, errors.New("clipboard read timeout")
		}
	}
}

func encodeWL(objID uint32, opcode uint16, args ...any) []byte {
	bodyLen := 0
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			bodyLen += 4
		case string:
			bodyLen += 4 + pad4(len(v)+1)
		}
	}
	total := 8 + bodyLen
	buf := make([]byte, total)
	binary.LittleEndian.PutUint32(buf[0:4], objID)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(total<<16)|uint32(opcode))
	off := 8
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			binary.LittleEndian.PutUint32(buf[off:off+4], v)
			off += 4
		case string:
			slen := len(v) + 1
			binary.LittleEndian.PutUint32(buf[off:off+4], uint32(slen))
			copy(buf[off+4:], v)
			off += 4 + pad4(slen)
		}
	}
	return buf
}

func encodeRegistryBind(registryID, name uint32, iface string, version, newID uint32) []byte {
	slen := len(iface) + 1
	total := 8 + 4 + 4 + pad4(slen) + 4 + 4
	buf := make([]byte, total)
	binary.LittleEndian.PutUint32(buf[0:4], registryID)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(total<<16)|uint32(wlRegistryBind))
	off := 8
	binary.LittleEndian.PutUint32(buf[off:off+4], name)
	off += 4
	binary.LittleEndian.PutUint32(buf[off:off+4], uint32(slen))
	off += 4
	copy(buf[off:], iface)
	off += pad4(slen)
	binary.LittleEndian.PutUint32(buf[off:off+4], version)
	off += 4
	binary.LittleEndian.PutUint32(buf[off:off+4], newID)
	return buf
}

func decodeWLString(payload []byte) (string, int, bool) {
	if len(payload) < 4 {
		return "", 0, false
	}
	slen := int(binary.LittleEndian.Uint32(payload[0:4]))
	if slen <= 0 || slen > 64*1024 {
		return "", 0, false
	}
	padded := pad4(slen)
	if 4+padded > len(payload) {
		return "", 0, false
	}
	s := string(payload[4 : 4+slen-1])
	return s, 4 + padded, true
}

func pad4(n int) int {
	return (n + 3) &^ 3
}

func minUint32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}
