// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

func decodeFilter(data []byte) []unix.SockFilter {
	var program []unix.SockFilter
	for i := 0; i+8 <= len(data); i += 8 {
		program = append(program, unix.SockFilter{
			Code: binary.LittleEndian.Uint16(data[i:]),
			Jt:   data[i+2],
			Jf:   data[i+3],
			K:    binary.LittleEndian.Uint32(data[i+4:]),
		})
	}
	return program
}

// evalFilter runs the tiny subset of cBPF these filters use: load nr or
// args[1], jump if equal, return. It lets the test check the policy directly
// instead of trusting the byte layout.
func evalFilter(program []unix.SockFilter, nr, arg1 uint32) uint32 {
	var accumulator uint32
	for pc := 0; pc < len(program); {
		instruction := program[pc]
		switch instruction.Code {
		case bpfLoadAbs:
			switch instruction.K {
			case 0:
				accumulator = nr
			case 24:
				accumulator = arg1
			default:
				return seccompKill
			}
			pc++
		case bpfJumpEq:
			if accumulator == instruction.K {
				pc += 1 + int(instruction.Jt)
			} else {
				pc += 1 + int(instruction.Jf)
			}
		case bpfReturn:
			return instruction.K
		default:
			return seccompKill
		}
	}
	return seccompKill
}

func TestSeccompAllowlist(t *testing.T) {
	program := seccompFilter()
	if got := evalFilter(program, uint32(unix.SYS_READ), 0); got != seccompAllow {
		t.Errorf("read was not allowed: %#x", got)
	}
	if got := evalFilter(program, uint32(unix.SYS_IOCTL), 0x5412); got != seccompAllow {
		t.Errorf("ioctl was not allowed: %#x", got)
	}
	for _, syscall := range []int{unix.SYS_SOCKET, unix.SYS_CONNECT, unix.SYS_BIND, unix.SYS_SENDTO, unix.SYS_RECVFROM} {
		if got := evalFilter(program, uint32(syscall), 0); got != seccompKill {
			t.Errorf("network syscall %d was not killed: %#x", syscall, got)
		}
	}
}

func TestSeccompDiagnosticFilterTrapsUnlistedCalls(t *testing.T) {
	program := seccompFilterWithDefault(seccompTrap)
	if got := evalFilter(program, uint32(unix.SYS_READ), 0); got != seccompAllow {
		t.Errorf("diagnostic filter changed allowed read: %#x", got)
	}
	if got := evalFilter(program, uint32(unix.SYS_SOCKET), 0); got != seccompTrap {
		t.Errorf("diagnostic filter action = %#x, want SIGSYS trap", got)
	}
	if got := evalFilter(seccompFilter(), uint32(unix.SYS_SOCKET), 0); got != seccompKill {
		t.Errorf("production filter action = %#x, want kill", got)
	}
	serialized := decodeFilter(seccompFilterBytesWithDefault(seccompTrap))
	if got := evalFilter(serialized, uint32(unix.SYS_SOCKET), 0); got != seccompTrap {
		t.Errorf("serialized diagnostic filter action = %#x, want SIGSYS trap", got)
	}
}

func TestSeccompTerminalFilter(t *testing.T) {
	program := decodeFilter(seccompTerminalFilter())
	if got := evalFilter(program, uint32(unix.SYS_IOCTL), 0x5412); got != seccompKill {
		t.Errorf("TIOCSTI was not killed: %#x", got)
	}
	if got := evalFilter(program, uint32(unix.SYS_IOCTL), 0x540e); got != seccompKill {
		t.Errorf("TIOCSCTTY was not killed: %#x", got)
	}
	if got := evalFilter(program, uint32(unix.SYS_IOCTL), 0x5401); got != seccompAllow {
		t.Errorf("ordinary ioctl was not allowed: %#x", got)
	}
	if got := evalFilter(program, uint32(unix.SYS_READ), 0); got != seccompAllow {
		t.Errorf("read was not allowed by the terminal filter: %#x", got)
	}
}

func TestSeccompFilterIsSmallEnough(t *testing.T) {
	if len(seccompFilter()) >= 4096 {
		t.Fatal("filter exceeds the kernel instruction limit")
	}
	if len(seccompFilterBytes())%8 != 0 {
		t.Fatal("filter is not a whole number of cBPF instructions")
	}
}

func TestSeccompRefusesStartupProbesWithoutKilling(t *testing.T) {
	program := seccompFilter()
	for _, number := range []int{unix.SYS_GET_MEMPOLICY, unix.SYS_MLOCK} {
		if got := evalFilter(program, uint32(number), 0); got != seccompErrno|uint32(unix.ENOSYS) {
			t.Errorf("syscall %d action = %#x, want ENOSYS errno", number, got)
		}
	}
	for _, number := range seccompRefusedSyscalls() {
		for _, allowed := range seccompSyscalls() {
			if number == allowed {
				t.Fatalf("syscall %d is both refused and allowed", number)
			}
		}
	}
	for _, killed := range []int{unix.SYS_SET_MEMPOLICY, unix.SYS_MBIND, unix.SYS_MLOCK2, unix.SYS_MLOCKALL, unix.SYS_SOCKET} {
		if got := evalFilter(program, uint32(killed), 0); got != seccompKill {
			t.Errorf("syscall %d action = %#x, want kill", killed, got)
		}
	}
}
