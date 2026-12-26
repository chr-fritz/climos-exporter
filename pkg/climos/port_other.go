//go:build !linux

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

import "go.bug.st/serial"

// openKeepingFaultyBytes only opens the port: releases are built for Linux, and
// the serial library supports space parity on no other Unix.
func openKeepingFaultyBytes(dev string, mode *serial.Mode) (serial.Port, error) {
	return serial.Open(dev, mode)
}
