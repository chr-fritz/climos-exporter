/*
 * Copyright © 2023-2026 Christian Fritz <mail@chr-fritz.de>
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package climos

import (
	"fmt"
	"log/slog"

	"go.bug.st/serial"
	"golang.org/x/sys/unix"
)

// openKeepingFaultyBytes opens the port with the kernel's parity check off. The
// first two characters of every frame carry the ninth bit and so fail space
// parity, and with the check on the kernel hands out 0x00 for them. The FTDI
// driver flags whole USB packets, so intact neighbours are lost along with them.
//
// The serial library neither exposes its descriptor nor lets anyone open the
// device after it, so the descriptor used for the change is opened first.
func openKeepingFaultyBytes(dev string, mode *serial.Mode) (serial.Port, error) {
	fd, err := unix.Open(dev, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dev, err)
	}
	defer func() { _ = unix.Close(fd) }()

	port, err := serial.Open(dev, mode)
	if err != nil {
		return nil, err
	}

	if err := disableParityCheck(fd); err != nil {
		// The framer can still repair most frames, so reading on beats giving up.
		slog.Warn("Can not turn off the parity check, frames will be lost", "device", dev, "error", err)
	}
	return port, nil
}

func disableParityCheck(fd int) error {
	settings, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return fmt.Errorf("read line settings: %w", err)
	}
	settings.Iflag &^= unix.INPCK
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, settings); err != nil {
		return fmt.Errorf("write line settings: %w", err)
	}
	return nil
}
