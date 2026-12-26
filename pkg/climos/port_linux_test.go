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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// Test_reader_openPort covers the setting that decides whether half of the
// frames arrive. Mark parity keeps the check, because telling the marked
// characters from the others is all that mode is for.
func Test_reader_openPort(t *testing.T) {
	tests := []struct {
		parity Parity
		checks bool
	}{
		{ParitySpace, false},
		{ParityMark, true},
	}
	for _, tt := range tests {
		t.Run(string(tt.parity), func(t *testing.T) {
			master, dev := openPseudoTerminal(t)

			port, err := openPort(dev, tt.parity)
			require.NoError(t, err)
			defer func() { require.NoError(t, port.Close()) }()

			settings, err := unix.IoctlGetTermios(master, unix.TCGETS)
			require.NoError(t, err)
			assert.Equal(t, tt.checks, settings.Iflag&unix.INPCK != 0)
		})
	}
}

func Test_reader_openPort_missingDevice(t *testing.T) {
	_, err := openPort("/dev/does-not-exist", ParitySpace)

	assert.ErrorIs(t, err, unix.ENOENT)
}

// openPseudoTerminal stands in for the adapter. Its master side reports the
// line settings of the device side, which the opened port locks for others.
func openPseudoTerminal(t *testing.T) (int, string) {
	t.Helper()
	master, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = unix.Close(master) })

	require.NoError(t, unix.IoctlSetPointerInt(master, unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(master, unix.TIOCGPTN)
	require.NoError(t, err)
	return master, fmt.Sprintf("/dev/pts/%d", number)
}
