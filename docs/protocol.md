# The RS-485 protocol of the ventilation unit

Reconstructed from twelve daily recordings of the raw bytestream (February to
September 2026), cross-checked against `knx_Lueftung_Stellwert{type="actual"}`
and `shelly_power_w{instance="Lüftung"}` in Prometheus, against the groundwork
collected in `Paul_Novus300_RS485.xlsx`, and against the operating manual, which
is the only manufacturer document that describes this device rather than a
relative of it.

The unit is a PAUL CLIMOS F 200 Comfort in the R (rechts, Typ A) form: a
cross-counterflow enthalpy exchanger, which transfers moisture along with heat,
two volume-flow-constant fans and an integrated PTC defroster. It reports itself
as `CLIMOS200` running bus version 1.7.1. Its panel names the nodes as master
`SWZ0024B32B`, fan slave `SWZ0025B27A`, TFT 1 `ETA0036E31E` and defroster
`ST00064E26E`; a post-heater and an EWT damper are configurable but not fitted
here. Those four screens under Information are what several readings below are
checked against.

Because the exchanger moves moisture too, a recovery efficiency computed from
temperatures alone — as it is below — is the sensible part of the recovery only.

## Contents

- [The bytestream and its defect](#the-bytestream-and-its-defect)
- [Eleven bits per character](#eleven-bits-per-character)
- [How the bus is wired](#how-the-bus-is-wired)
- [Frame format](#frame-format)
- [Addresses and commands](#addresses-and-commands)
- [Payloads are register records](#payloads-are-register-records)
- [Register map](#register-map)
- [How the meanings were established](#how-the-meanings-were-established)
- [The predecessor generation](#the-predecessor-generation)
- [The ComfoAir protocol is a different bus](#the-comfoair-protocol-is-a-different-bus)
- [Preheater](#preheater)
- [Summer ventilation, and why there is no bypass register](#summer-ventilation-and-why-there-is-no-bypass-register)
- [Writing to the bus](#writing-to-the-bus)
- [Restarts](#restarts)
- [What the manufacturer documents](#what-the-manufacturer-documents)
- [Open points](#open-points)
- [Sources](#sources)

## The bytestream and its defect

The recordings up to 2026-12-26 consist of `0x00` to 56 %. More than half of
those nulls were never on the bus: the receiver put them there. The exporter
reads at space parity, the first two characters of every frame carry a ninth bit
that fails it, and with the parity check on (`INPCK` without `IGNPAR` or
`PARMRK`, which is what the serial library sets) Linux hands out `0x00` for every
character with an error. The FTDI driver takes the error from the status byte of
a USB packet and applies it to all characters in the packet, so intact
neighbours are lost along with the marked ones.

Turning the check off gives the characters as they were received. On 2026-12-26
it was off for fifteen minutes on the running exporter, with `stty -inpck`. Two
stretches of 398 737 bytes each, one from before and one from within that time:

|                                 | check on | check off |
| ------------------------------- | -------: | --------: |
| share of `0x00` bytes           |   57.1 % |    22.8 % |
| frames decoded                  |   27 577 |    51 054 |
| of these repaired               |   88.3 % |       0 % |
| data frames                     |   16 143 |    25 537 |
| time frames with a valid CRC    | 0 of 179 | 180 of 180 |

Both stretches are fifteen minutes long and hold the same number of bytes, so
the check adds nothing to the stream, it only overwrites. The idle line leaves no
trace either: without the check no run of twelve or more nulls remains.

The exporter turns the check off itself, in
[`port_linux.go`](../pkg/climos/port_linux.go).

Recordings made with the check on stay readable because the first byte can be
restored. Nearly every frame begins with `0x01`, the high byte of a device
address: when the CRC of the frame as received fails and its first byte is
`0x00`, the same window is checked once more with `0x01` substituted. The frame
as received is checked first because the master also sends frames that really
begin with `0x00`, see [the time frame](#the-time-frame). What the repair saves
in such a recording, measured on 2026-09-11:

| Frame type    | without repair |  with repair |       kept | Carries                        |
| ------------- | -------------: | -----------: | ---------: | ------------------------------ |
| `01 00 85 13` |         16 216 |       41 626 |     39.0 % | the four temperatures          |
| `01 00 85 03` |        295 875 |    1 419 124 |     20.8 % | a single register              |
| `01 01 87 83` |          7 482 |       29 472 |     25.4 % | device answers to the master   |
| `01 04 84 00` |            372 |      424 001 |      0.1 % | slave poll                     |
| `01 00 85 20` |              0 |        1 438 |      0.0 % | filter countdown, fan setpoint |
| `01 00 85 21` |              2 |        1 437 |      0.1 % | operating hour counters        |
| **total**     |    **320 939** | **2 691 263** | **11.9 %** |                               |

The repair brings back the first byte and nothing else. Frames that lost more
stay lost, about half of them, and unevenly: the temperatures arrived 444 times
out of 447, the panel message in `0x09` 15 times out of 179. Counts and rates in this
document that were taken from recordings before 2026-12-26 are therefore lower
bounds.

`climos_frames_total{result="repaired"}` stays near zero while the check is off.
A rising share means it is on again.

## Eleven bits per character

The exporter reads the line as eight data bits with space parity and one stop
bit, in [`reader.go`](../pkg/climos/reader.go). That setting is load-bearing
rather than a detail: it makes a character eleven bits long, and the only reason
clean frames come out at all is that the line sends eleven bit characters. 8N1
would be ten bits and would desynchronise on the first byte.

Where the eleventh bit comes from is documented for the predecessor generation.
On a Novus 300 it was traced with a logic analyser as 9600 baud, nine data bits
and one stop bit — the multi-processor communication mode of the Atmel
controllers inside — and the ninth bit marks a character as an address rather
than as data. A PC UART reads such a line by putting its parity bit where the
ninth data bit sits, which is what space parity does; the people who did it used
8S1 and 8M1 to select the two halves of the traffic.

This generation still sets that marker. Mark parity passes exactly the
characters space parity rejects, so one recording in each mode settles it, and on
2026-09-13 the exporter ran three minutes at mark parity. Over 54 715 bytes from
each mode:

| | space | mark |
| ---------------------- | -----: | -----: |
| share of `0x00` bytes  | 52.0 % | 90.5 % |
| frames recovered       |  4 569 |    409 |
| first byte intact      |  5.3 % |  100 % |
| first byte repaired    | 94.7 % |    0 % |

The two modes are exact complements, which is what a marked character looks like:
it passes mark parity every single time — 409 frames out of 409, not one repair —
and fails space parity almost always. The byte the framer restores is therefore
not a guess about an address space. It is the frame marker itself, and its eight
data bits are `0x01`.

It is the first marked character, not the only one. The ESPHome component in
[IggePop/esphome-climos200](https://github.com/IggePop/esphome-climos200), which
also transmits on this unit, measured the ninth bit with edge timing on an ESP32
and found it on byte 0 *and* byte 1, and the devices ignore a frame whose second
byte lacks it. The comparison above cannot see the second marker: byte 1 carries
the data bits `0x00`, and a null that fails parity looks like every other null.
Both runs had the parity check on, which is what makes the two modes differ.

Mark parity is no way to run the bus, because the data characters are the ones
failing it: nine bytes in ten arrive as `0x00` and eleven times fewer frames
survive. What it buys is the knowledge that the marker is there.

With the check on, the first byte survives only where the USB packet it travels in
carries no error flag, which is why a fifth of the frames that follow another one
back to back slipped through intact.

## How the bus is wired

The unit carries a single RJ45 socket next to the mains inlet. A CAT5 cable runs
from there to an *Adapterplatine*, a small board with two RJ45 sockets and a five
pole screw terminal X1, and a shielded four core cable carries on from X1 to the
control panel.

| X1  | Core        | Signal |
| --- | ----------- | ------ |
| 1   | red         | 24P    |
| 2   | white       | RX     |
| 3   | yellow      | TX     |
| 4   | black       | GND    |
| 5   | aluminium   | shield |

RX and TX are not two directions. They are the two halves of the differential
pair, and an owner of the same board wired X1.2 to A+ and X1.3 to B− and read the
bus cleanly. X1.1 carries the 24 V that powers the panel over the same cable.

The exporter hangs on the second RJ45 socket of the Adapterplatine, which makes
it a stub off a junction rather than an end of the line: the ends are the master
at one side and the panel at the far side of the X1 cable. So it gets no
termination, and the 120 Ω pads on the USB adapter stay unpopulated. Its RS-485
side is galvanically isolated and controls the transmit direction by itself,
which is worth knowing for the writing section below.

Whether the line has a fail-safe bias is open. The nulls that seemed to show it
has none came from the parity check, and without the check the idle line produces
no characters, so nothing here asks for one.

One caution the manual is explicit about: the RJ45 sockets serve the internal bus
and nothing else, and any other use damages the control and operating modules.
The 24 V shares those pins.

## Frame format

```
 0    1    2     3     4    5    6 …
+----+----+-----+-----+----+----+-------------+
| Address | Cmd | Len | CRC     | Payload     |
+----+----+-----+-----+----+----+-------------+
```

- **Address** two bytes big endian, always `0x01xx`.
- **Len** counts the payload only. Bit 7 is a flag, not length: `0x83` means
  three payload bytes. Acknowledgements always set it.
- **CRC** 16 bit CCITT over the header without the CRC bytes plus the payload,
  stored little endian. Implemented in [`crc.go`](../pkg/climos/crc.go).

## Addresses and commands

| Address             | Meaning                                         | Seen                           |
| ------------------- | ----------------------------------------------- | ------------------------------ |
| `0x0100`            | register space, target of every data frame      | continuously                   |
| `0x0101`            | master                                          | identity, every device answer  |
| `0x0104`            | slave                                           | ~424 000 polls/day             |
| `0x0108`, `0x0109`  | further participants                            | ~320 000 / 350 000 per day     |
| `0x0102` … `0x010c` | full address range, scanned twice each at start | only at a restart              |
| `0x01ff`            | broadcast poll                                  | ~9 600 per day                 |

Only `0x0104`, `0x0108` and `0x0109` answer the startup scan, and each reports
an article number while doing so. The panel names those numbers, which pins each
address to a device:

| Address  | Article       | Panel calls it            |
| -------- | ------------- | ------------------------- |
| `0x0104` | `ETA0036E31E` | TFT 1, the control panel  |
| `0x0108` | `SWZ0025B27A` | fan slave                 |
| `0x0109` | `ST00064E26E` | defroster                 |

The bus names two of them in full — `0x88` reads `Fan controller` and `0x8b`
reads `Touch TFT 1`, which is the panel's own wording for `ETA0036E31E` — but
the third has no name on the bus: `0x09`, which looks like a third name slot,
carries the panel's message instead, see the live values. The master itself is
`SWZ0024B32B`. It is not in the scan, but its article number is register `0x03`,
the first record of the restart dump after the bus version. In the recordings
made with the parity check on, that frame never has a valid CRC — everything
behind `0x0b` reads as nulls — so the number shows only in the raw bytes. The remaining addresses are asked twice and
stay silent, which matches the panel's list of attached devices — master,
control unit, fan slave and defroster are ticked, the heater and the EWT damper
are not. The address map in the `Adressen` sheet does not apply to this
firmware: it assigns `0x0105` and `0x0106` to the defroster and the electric
heater, and nothing answers at either address here.

The address space itself is inherited. The predecessor uses the same
`0x0100` … `0x01ff` range, with `0x0101` the master, `0x0102` the control panel
and `0x0104` the fan slave, and its startup scan also asks every address twice.
What moved is which device type sits where — here the panel answers at `0x0104`
and the fan slave at `0x0108`. The six device types the panel lists are the same
six as there: master, control unit, fan slave, defroster, heating register, EWT
damper. Addresses belong to a type rather than being handed out freely: on the
predecessor a device that registered as a panel at `0x0112` made the master
expect a fan slave at `0x0114` and a defroster at `0x0115`, and report a
defroster communication fault when neither answered.

Data frames cannot be traced back to individual devices. They all go to
`0x0100`, and which register they carry does not depend on who was polled last:
after a poll to `0x0104`, 38 % of the following frames carry `0x0e` and 31 %
carry `0x1d`; after `0x0109`, 65 % carry `0x1d`. The master collects and reports
in bulk.

| Command         | Meaning                                                                            |
| --------------- | ---------------------------------------------------------------------------------- |
| `0x00`          | time frame from the master to `0x0000`, every 5 s, see below                        |
| `0x80` / `0x81` | enumeration request and answer, payload `00 00 01 07 01` plus article number         |
| `0x83`          | full dump request, `01 01 83 00`, answered with `01 00 83 00` and `0x00` – `0x94`     |
| `0x84`          | keep-alive poll, never carries a payload                                            |
| `0x85`          | register data to `0x0100` — everything worth exporting                              |
| `0x86` / `0x87` | the master asking a device for its receipt, and the receipt, see below              |

The full dump request is the last step of a panel's registration, and the
ESPHome component triggered it by sending the frame itself: the master pushes
every register within about a second, the devices register anew, and `0x1a`
drops from `0d` to `01` for about 13 s while the fan stops.

## Payloads are register records

A payload is not a struct at fixed offsets but a run of records
`<register id uint16 little endian><value>`. The width of a value is not on the
wire; it is fixed per register.

```
44 00 88   81 00 18 01   82 00 fa 00   83 00 18 01   84 00 ff 00
└─0x44─┘   └───0x81───┘  └───0x82───┘  └───0x83───┘  └───0x84───┘
   136        28.0 °C       25.0 °C       28.0 °C       25.5 °C
```

The width table comes from the complete register dump the master emits after
every restart: the ids ascend there, so the packet length pins each width down
unambiguously. The exceptions are `0x01`, `0x02` and `0x04`, whose widths follow
from the length of the time frame, and `0x03`, `0x05` – `0x07` and `0x0a`, read
from the raw bytes of the first dump frame. A decoder has to stop at the first
unknown register — without its width, everything behind it shifts.

Value types:

- **1 and 2 bytes** integer, little endian, and the only widths that hold a
  number. The width carries no sign of its own and the bus mixes both readings,
  so `climos_register` publishes the unsigned wire value and only the registers
  whose sign is established — the four temperatures, which go below zero every
  winter — are also published interpreted under their own metric.
- **3 and 4 bytes** the bus version, printed as `1.7.1`, and dates and times of
  day: four bytes weekday, day, month and year after 2000, three bytes second,
  minute and hour. All of them are left out of `climos_register`, where they
  would read as large nonsense integers.
- **5 bytes** counter: minute, hour, days uint16, years. A year is exactly 365
  days, checked against the rollover between the 2026-06-20 and 2026-07-20
  recordings.
- **11 and 16 bytes** ASCII. The 16 byte ones start with a device type byte
  followed by 15 characters of name.
- **8 bytes** bit field, see the weekly schedule.

### The time frame

Every five seconds the master sends `00 00 00 0e .. .. 01 00
[weekday][day][month][year] 02 00 [s][min][h] 04 00 00`: command `0x00` to
address `0x0000`, carrying three register records. The weekday counts from
Monday as 0 — 2026-11-28 came through as `05 1c 0b 1a`, a Saturday. In the
recordings made with the parity check on, only the date survives and the CRC
holds for about one frame a day, 1 of 17 266 on 2026-11-28; without the check
every one is valid.
Nobody receipts the date and the time; when they are set, the master takes them
over and repeats them the same way, as it does with other values it takes over
itself, such as `00 00 85 03 .. .. 07 00 00` for switching the unit off.

## Register map

### Live values

| Reg    | Width | Meaning                          |   Rate | Observed         | Confidence |
| ------ | ----: | -------------------------------- | -----: | ---------------- | ---------- |
| `0x81` |     2 | supply air, T2, 0.1 °C           | 3.5 s  | 20.4 – 31.0 °C   | measured   |
| `0x82` |     2 | outdoor air, T1, 0.1 °C          | 3.5 s  | −1.5 – 29.4 °C   | measured   |
| `0x83` |     2 | extract air, T3, 0.1 °C          | 3.5 s  | 24.5 – 30.5 °C   | measured   |
| `0x84` |     2 | exhaust air, T4, 0.1 °C          | 3.5 s  | 5.5 – 30.7 °C    | measured   |
| `0x55` |     2 | fan setpoint, 0.1 %              | 2.1 s  | 24.6 – 70.0 %    | measured   |
| `0x1d` |     1 | run state                        | 0.1 s  | 0, 1, 3, 4       | inferred   |
| `0x1a` |     1 | status word                      | 0.3 s  | 0, 1, 13         | inferred   |
| `0x08` |     1 | unit on, set through `0x07`      | 5 s    | 0, 1, 3          | inferred   |
| `0x0e` |     1 | error code, never ≠ 0 in 12 days | 0.25 s | 0                | inferred   |
| `0x62` |     1 | fan stage previewed on the panel | event  | 0, 11, 12        | measured   |
| `0x27` |     1 | fan stage or mode actually run   | event  | 1 – 6            | measured   |
| `0x28` |     1 | operating mode selected          | event  | 2, 4, 5, 6       | measured   |
| `0x29` |     1 | operating mode to fall back to    | event | 5, 6             | measured   |
| `0x44` |     1 | unidentified, 136 – 141          | 3.5 s  | see below        | open       |
| `0x25` |     1 | constant 0x36                    | 60 s   | 54               | open       |
| `0x09` |    16 | panel message, see below         | 60 s   | `00`, `41` + 15 spaces | measured |

`0x09` went from `00` to `41` (`A`) on 2026-11-13 at 09:47, in the same minute
the day field of the filter countdown reached zero, and the panel's
Aktuelle Meldung screen read *Filter wechseln* two hours later. It stayed `41`
while the countdown stood at zero and went back to `00` on 2026-11-14 at 12:56,
in the minute the filter runtime was reset. The fifteen bytes behind it stayed
spaces. Whether `41` is a character or a bit field, and which other messages it
carries, takes a second message to tell.

`0x27`, `0x28` and `0x29` carry the mode codes from the `Lüfterstufen` sheet: 1
– 3 fan stage, 4 boost, 5 away, 6 automatic. `0x28` holds the mode selected and
`0x29` the one to fall back to. `0x27` is what the fans actually run: in
automatic it carries the stage of the weekly programme while `0x28` stays at 6,
and while a stage is previewed on the panel it carries that stage. Here it
mostly equals `0x28`, because automatic follows the 0-10 V input rather than the
weekly programme.

The manual says what the two special modes are, which the recordings could only
describe from the outside. Boost runs at the air volume of fan stage 3 for a
duration set between 15 and 120 minutes in five minute steps, and it interrupts
the current mode rather than replacing it. Away is a humidity protection
programme, not a low speed: it runs fan stage 1 for 15, 30 or 45 minutes of
every hour and stops in between. Both durations are on the bus: `0x3b` holds the
boost duration and `0x3c` the away interval. The 30 minutes `0x3c` held until
2026-09-12 is why away looked like equal spells of running and standing still.

`0x1d` reads 1 in normal operation, drops to 0 during an orderly shutdown and
reports 3 for the first seconds after a start.

`0x1a` read 13 through all twelve recordings and now reads 37, which is bit 3
giving way to bit 5 at the moment the summer ventilation started. During the
switch it passed through 45, which is both bits at once. Bit 3 is the exhaust
fan: it drops when the summer ventilation stops that fan, and while the devices
register anew after a full dump request, when the fan stops too. Bit 5 marks the
summer ventilation.

`0x62` is the preview of a fan stage while it is being set on the panel: `0b`,
`0c` and `0d` for stages 1 to 3, which the fan slave runs at once, and `00` ends
the preview. On 2026-09-12 at 19:41 it read `0b` while `0x27` ran stage 1, then
`0c` with `0x27` at 2, and fell to 0 as `0x27` returned to 6. It is not in the
restart dump, so its width comes from the frame that carried it behind `0x2e`:
one byte.

`0x08` reports whether the unit is switched on, 1 on and 0 off, and is set
through `0x07`, which the restart dump holds at 1. It goes to 0 immediately
before a controlled shutdown. While the unit comes up it also takes 3: the frames
carrying it, for instance in the starts of 2026-08-05, 08-06 and 08-21, sit next
to `0x1d` = 3, and the next `0x08` to arrive reads 1 again. In steady operation
the master repeats the register every five seconds, but with the receiver's
parity check on only a few of those frames a day arrive, three on 2026-07-20,
all reading 1. That leaves the 3 standing for hours: on 2026-08-06 the next 1
came through seven and a half hours later. The metric is called
`climos_lifecycle_state`, a name from a narrower reading as a start and shutdown
marker.

### Counters, five bytes

| Reg    | Meaning                                        |      2026-06-20 |     2026-09-11 | Advance                   |
| ------ | ---------------------------------------------- | --------------: | -------------: | ------------------------- |
| `0x26` | operating time, total                | 3 y 342 d 21:04 | 4 y 58 d 06:06 | +1 min per running minute |
| `0x85` | operating time, fan                  | 3 y 322 d 07:27 | 4 y 37 d 16:29 | as above                  |
| `0x3e` | time left until the filter change    |     145 d 17:34 |     63 d 08:34 | −1 day per day            |
| `0x3d` | configured filter interval           |     160 d 00:00 |    160 d 00:00 | —                         |
| `0x3f` | counter, only in the restart dump    |      11 d 00:00 |     11 d 00:00 | —                         |

The panel's Betriebsstunden screen shows both counters side by side and settles
what they are: on 2026-09-12 at 12:15 it read 4 y 59 d 17:17 under *insgesamt*
and 4 y 39 d 03:40 under *Lüfter*, which is 131 303 820 s and 129 526 800 s. The
exporter reported 131 303 880 and 129 526 860 one tick later. The 20 d 13:37 gap
between the two counters is simply the time the unit has been powered without
the fan running.

The Filterlaufzeit screen does the same for the filter: 160 days configured,
62 days left. That is `0x3d`, not `0x3a` = 100, which was the earlier reading
here and is wrong — `0x3a` is unidentified again. Both operating counters run
only while the unit has power, so their distance from wall clock time is
accumulated downtime.

The panel drops the hours of the countdown: it shows the day field only, and it
asks for the filter change as soon as that field is zero — on 2026-11-13 at
09:47, with 23:59 still left in `0x3e` and `0x09` raising the message.
`climos_filter_remaining_seconds` therefore reaches zero about a day after the
panel's request.

At zero `0x3e` stops: on 2026-11-14 it reached `0000000000` at 09:47 and held
it, still sent every minute, until the reset at 12:56. It neither wraps nor
counts the overrun. The reset screen takes the remaining time as its input, and
the 150 days entered there arrived in one frame as both `0x3e` and `0x3d`, so
the reset sets the interval too. `0x28` and `0x29` followed within a second,
re-sending the unchanged mode, and `0x09` cleared 25 seconds later.

### Identity, only during the startup scan

| Reg            | Width | Value                   | Meaning                                    |
| -------------- | ----: | ----------------------- | ------------------------------------------ |
| `0x00`         |     3 | `01 07 01`              | bus version, shown as 1.7.1 on the panel   |
| `0x03`         |    11 | `SWZ0024B32B`           | article number of the master               |
| `0x0d`         |    11 | `ETA0036E31E`           | article number of TFT 1                    |
| `0x19`         |    11 | `SWZ0025B27A`           | article number of the fan slave            |
| `0x1c`         |    11 | `ST00064E26E`           | article number of the defroster            |
| `0x88`         |    16 | `c2` + `Fan controller` | type byte and name of the fan slave        |
| `0x8b`         |    16 | `c7` + `Touch TFT 1`    | type byte and name of TFT 1                |
| `0x89`, `0x8c` |     4 | `06 08 0a 17`           | date per device, Sunday 2023-10-08         |
| `0x8a`, `0x8d` |     3 | `09 2f 0c`, `24 2e 0c`  | time per device, 12:47:09 and 12:46:36     |

### Settings

Unchanged across all twelve recordings. They reach the bus on exactly two
occasions: the master publishes one the moment it changes, and it publishes all
of them in the register dump after a restart. On a day with neither, not one of
them appears — of the nine daily dumps, the three carrying a restart report all
124 registers and the other six report 15 to 18.

That decides which recording answers which question. A change is caught by any
recording that covers the moment it was made, which is why a hysteresis set on
the panel shows up in Prometheus straight away. Reading the *complete*
configuration, or comparing one state against another, needs a restart dump on
each side:

```
climos-exporter replay <after>.bin --against <before>.bin
```

| Reg             | Value                       | Meaning                                                    |
| --------------- | --------------------------- | ---------------------------------------------------------- |
| `0x1b`          | bit field                   | feature releases, bit 7 frees the summer ventilation        |
| `0x2d` – `0x30` | 17, 18, 47, 85              | `0x2e` – `0x30` are fan stages 1 to 3 in percent            |
| `0x31` – `0x33` | −5, −5, −5                  | debalancing per stage                                      |
| `0x3b`          | 35 min                      | boost duration                                             |
| `0x3c`          | 45 min/h                    | away interval, minutes of stage 1 per hour                 |
| `0x41`          | 24.0 °C                     | t_som, summer ventilation threshold                        |
| `0x43`          | 2.0 K                       | H_som, hysteresis on t_som                                 |
| `0x49`          | 13.0 °C                     | t_aul_min, below which summer ventilation stays off        |
| `0x34` – `0x39` | 17, 25, 38, 47, 56, 64      | the step ladder the sheet attributes to an LED panel       |
| `0x3a`          | 100                         | unidentified                                               |
| `0x4d` – `0x50` | 17, 17, 100, 100            | 0-10 V: Umin 1.7 V, n_min 17 %, Umax 10.0 V, n_max 100 %   |
| `0x51` – `0x54` | 50, 20, 190, 80             | 4-20 mA: Imin, n_min, Imax, n_max                          |
| `0x4a` – `0x4c` | −2.0, −3.0, −3.0 °C         | frost protection thresholds, one per mode                  |
| `0x7b`          | 2                           | frost protection mode: 0 eco, 1 sicher, 2 Feuchte-WT       |
| `0x56`, `0x60`  | 22.0 °C                     | unidentified                                               |
| `0x64` – `0x78` | 21 registers of 8 bytes     | weekly schedule                                            |

The manual names three frost protection modes — *eco*, *sicher* and
*Feuchte-WT*, each with its own threshold, the last being the standard for an
enthalpy exchanger and the only one that applies to this device. Three modes
with one threshold each is what `0x4a` – `0x4c` are, rather than three unrelated
limits, and `0x7b` selects the mode: it holds 2, Feuchte-WT. At the threshold
the fans are switched off for a while; on a Comfort the PTC defroster is
energised first and the fans follow only if that is not enough.

The fan stages are settled. The panel's Lüfterstufen screen shows 18 %, 47 % and
85 %, and when stage 1 was moved from 17 % to 18 % it was `0x2e` that followed,
so `0x2e` – `0x30` are the three stages and the `0x2d` in front of them is
something else. The manual's constraint of 20 % < LS1 does not hold in this
firmware, which accepts and displays 18 %.

The filter interval is settable from 30 to 180 days in steps of ten, which the
160 and later 150 days in `0x3d` fit. The panel also counts how far the interval
has been exceeded, and that counter has no register here yet. `0x3e` does not do
it, since it holds zero while overdue. `0x3f`, which holds 11 days and appears
only in the restart dump, is the obvious candidate, but it did not reach the bus
during the three overdue hours on 2026-11-14 or at the reset.

`0x4d` – `0x50` give the characteristic of the analog input:
`n% = 17 + (U − 1.7) · (100 − 17) / (10 − 1.7)`, and because `83 / 8.3 = 10`
that reduces to `n% = 10 · U`. The KNX setpoint in percent therefore lands in
the unit one to one as the fan setpoint — which is exactly what `0x55` measures.

Both endpoints are confirmed twice over. The manual describes exactly this pair
of points — a start value p1 and an end value p2 with a straight line between
them, over a fan speed range of 17 % to 100 % — and Novus owners were told by
Paul's service to put the analog input into the sensor automatic mode and then
read 1.7 V as 17 % and 10 V as 100 %, which is what these four registers hold.
The current input has a plausibility check on top: below 3 mA for more than a
second is a fault, cleared again above 3.5 mA for a second.
On the predecessor the analog value was mapped internally onto seven fan stages;
here it is not, and `0x55` follows the setpoint to the tenth of a percent. The
input reaches nothing else either: the bypass cannot be driven from outside, and
without a control panel on the bus the unit falls back to a reduced emergency
programme.

### Weekly schedule

21 registers of 8 bytes are exactly 7 days × 24 h at 2 bits per quarter hour, as
the sheet guessed. Three registers cover one day: 00:00–08:00, 08:00–16:00,
16:00–24:00.

```
Mon-Fri   aa aa aa aa aa aa aa aa · 5f 55 55 55 55 55 55 55 · aa aa aa aa aa aa aa aa
Sat-Sun   aa aa aa aa aa aa aa aa · aa aa aa aa aa aa aa aa · aa aa aa aa aa aa aa aa
```

`0xaa` is `10` repeated, so stage 2; `0x55` is `01`, so stage 1, and `00` stops
the fans. Within a byte the first quarter hour sits in the two lowest bits,
which the ESPHome component confirmed by writing a programme and reading it back
on the panel. The stored programme drops to stage 1 during the working day from
Monday to Friday and holds stage 2 at the weekend; the `0x5f` is stage 3 from
08:00 to 08:30, followed by stage 1.

It is not in effect: the unit runs off the 0-10 V input, and `0x55` follows the
KNX setpoint even where the programme would ask for something else.

## How the meanings were established

**The four temperatures** through an energy balance, independent of any label.
On 2026-03-05: outdoor 1.5 °C, extract 25.5 °C, supply 21.0 °C, exhaust 5.5 °C.
Recovery on the supply side (21.0 − 1.5)/(25.5 − 1.5) = 81 %, on the exhaust
side (25.5 − 5.5)/(25.5 − 1.5) = 83 %. On 2026-08-06 the same calculation gives
85 % and 84 %. Only this assignment yields a plausible, balanced counterflow.

**The fan setpoint `0x55`** through the KNX setpoint. On 2026-08-14 the CO₂
control drove the analog actuator from 25 % to 70 % and back:

| Time  | `knx_Lueftung_Stellwert` | `shelly_power_w` |  `0x55` | `0x44` |
| ----- | -----------------------: | ---------------: | ------: | -----: |
| 14:14 |                   25.1 % |           15.6 W |  24.6 % |    138 |
| 14:29 |                   40.4 % |           30.4 W |  43.7 % |    138 |
| 14:39 |                   60.0 % |           69.1 W |  61.3 % |    138 |
| 14:49 |                   70.2 % |           98.3 W |  70.0 % |    138 |
| 15:19 |                   39.2 % |           29.2 W |  35.3 % |    137 |
| 15:39 |                   29.4 % |           15.6 W |  29.1 % |    137 |

On 2026-07-09 the same happens with an excursion to 45.5 %, where `0x55` reads
458. `0x44` does not move in either case, which rules it out as air volume or
fan speed.

**The operating mode `0x27`, `0x28` and `0x29`** were watched live on
2026-09-12 while the modes were selected on the panel one after another, with
`shelly_power_w` alongside:

| Mode selected | `0x27` | `0x28` | `0x29` | Power draw |
| ------------- | -----: | -----: | -----: | ---------: |
| automatic     |      6 |      6 |      6 |     19 W   |
| boost         |      4 |      4 |  **6** |    103 W   |
| away          |      5 |      5 |  **5** |     16 W   |
| fan stage 2   |      2 |      2 |      2 |            |

Both modes take effect, boost upward and away downward. Away running stage 1 for
part of every hour is what the four minutes caught above cannot show and the
manual states outright. Selected from the panel, a mode shows in `0x27` and
`0x28` alike; `0x29` follows every selection except the boost, where it holds at
6. That fits a field holding the mode to return to: a boost expires by itself,
while away and a fixed fan stage last until they are changed. The same boost is
in the recordings: on 2026-07-20 `0x28` read 4 from 08:25:11 to 08:54:19 and the
draw sat at 94 to 97 W for exactly those 29 minutes.

What does *not* move through any of it is `0x55`, which held 24.7 % throughout,
and `0x44`, which held 139. So `0x55` reports the 0-10 V input and nothing else
— not the fan's actual output — and no register in this map reports that output.
For "when was boost active" the answer is therefore `0x27`/`0x28` for the panel
and `0x55` for KNX: a boost driven over KNX is a short upward excursion of
`0x55` while the mode stays at 6, one pressed on the panel is the mode going to
4 while `0x55` stays put.

**The settings registers** through the panel. On 2026-09-12 six settings were
changed and photographed, and the dump from that day was held against the last
one carrying a restart, which gives the full configuration on both sides:

```
climos-exporter replay 2026-09-12.bin --against dumps/2026-08-21.bin
```

Six registers differed and each one matched a photograph: `0x2e` 17 → 18 for fan
stage 1, `0x3b` 30 → 35 for the boost duration, `0x3c` 30 → 45 for the away
interval, `0x43` 5 → 10 for the summer ventilation hysteresis, and `0x1b` and
`0x1a` for the summer ventilation itself. Nothing else in the 124 registers
moved, which is what makes the assignment tight: a changed setting and a changed
register, with no third candidate to choose between.

The photographs stay out of the repository and sit beside the checkout in
`fotos/`, numbered in the order they were taken so that the before and after of
each screen sit next to each other. What each one showed is written into the
tables here, which is what a later reader can work from.

**The device answers `0x87`** are delivery receipts. The master asks a device
with `01 xx 86 00`, and the device answers `01 01 87 83 .. .. 00 [CRC lo][CRC
hi]` with the CRC of the data frame it received. The ESPHome component in
[IggePop/esphome-climos200](https://github.com/IggePop/esphome-climos200)
confirmed that for every frame it sent and for every frame of the panel, and the
recordings agree: on 2026-11-28, 29 376 of 29 378 valid answers carry the CRC
field of a `0x85` frame within the 400 bytes before them, where a random two
byte value appears in that window 0.1 % of the time. Against the previous valid
frame only 2 % match, and against the last twelve 14 %, because the receipted
frame is usually one the framer here has lost. Date and time are receipted by
nobody; the master takes them over itself.

## The predecessor generation

`Paul_Novus300_RS485.xlsx` is not a manufacturer document. It was assembled in
January 2016 in the knx-user-forum thread on the ComfoAir plugin, where two
people logged a Novus 300 and a Focus 200 with an ATmega reading the bus in nine
bit mode and published six successive versions of the sheet. That settles both
why its structure fits and why its details do not: it describes the generation
before this one.

Its frame format is a different one:

```
<address, one nine bit character> <len> <type> <data …> <checksum>
```

The checksum is a plain XOR over every byte starting from `0xFE`, so that the
XOR across a complete frame including its checksum is zero. This unit uses a two
byte header, a command byte, a length byte whose bit 7 is a flag, and CRC-16
CCITT. Nothing written for the old format reads these frames.

What does carry over is the conversation. The master owns the bus and nobody
speaks unasked. It polls each device in turn, and a device answers either with
its standard reply or with the same reply carrying bit 7 set, which means
"something of mine changed"; the master then asks for the changed record and the
device sends it. Captured on a Novus 300 while a fan stage was selected on the
panel:

| Direction      | Frame                                          | Meaning                       |
| -------------- | ---------------------------------------------- | ----------------------------- |
| master → panel | `02 00 01 fd`                                  | poll                          |
| panel → master | `01 02 02 02 10 ed`                            | nothing changed               |
| panel → master | `01 02 02 82 10 6d`                            | something changed, bit 7 set  |
| master → panel | `02 02 03 00 10 ed`                            | send me what changed          |
| panel → master | `01 11 04 00 02 18 22 11 04 07 08 0f 03 01 …`  | the record, `03` is the stage |

That is the handshake the `Befehlsbeschreibung` sheet describes, now with a byte
level capture behind it. This unit answers its polls differently, with a receipt
for the last frame received, see `0x87` above. Bit 7 as a flag on a byte that
otherwise carries a number is the same convention this unit's length byte uses.

The same thread pins down what the fan slave is. The four NTC temperature
sensors, a Hall sensor, the motor control and the bypass control all hang on it,
and its status byte carried bits for whether the fans run, whether the target
speed is reached and, probably, whether the bypass is open. None of it reached
the bus as a number there: the slave answered polls and sent no temperatures at
all, which is why that thread ended without them. This unit publishes all four,
so the newer master asks for more than the old one did.

## The ComfoAir protocol is a different bus

Zehnder's ComfoAir units — and the Paul Santos and Wernig G90 that are the same
machine — speak a documented RS-232 protocol with working implementations for
FHEM, smarthome.py and the Wiregate. It is not this protocol and it does not
reach this unit. There a frame is `07 f0 <command, two bytes> <len> <data …>
<checksum> 07 0f`, acknowledged with `07 f3`, the checksum is the byte sum plus
173 modulo 256, a `0x07` inside the data is doubled, and a temperature is stored
as `(°C + 20) × 2`. The author of the smarthome.py plugin states plainly that
the Novus 300 has RS-485 instead and that his plugin does not work with it.

Its command table is still worth reading as a list of what a unit of this family
exposes, because several of those values have no register here yet: the bypass
position as one byte with three states — open, closed, stopped — along with its
summer mode, factor and correction; separate supply and extract percentages per
fan stage; the preheater state; and a comfort temperature settable from 12 °C to
28 °C.

## Preheater

The defroster is on the bus at `0x0109` and polled around 350 000 times a day;
it simply never had reason to run during any of the recordings. In the power
draw it is unmistakable: from 4 to 8 and from 20 to 24 January 2026,
`shelly_power_w{instance="Lüftung"}` rises from its 17 W baseline to hourly
averages around 250 W, peaking at 271 W on 5 January. The fan alone reaches only
about 98 W, and that at a 70 % setpoint.

The trigger is the outdoor temperature. On those January days the daily minimum
sat between −2 °C and −4 °C, and the frost protection thresholds in the
configuration are `0x4a` = −2.0 °C with `0x4b` and `0x4c` = −3.0 °C.

The recordings begin on 2026-02-21, and from then until November the daily
minimum never fell below −1 °C; the highest power draw between February and
April was 41 W and is fully explained by the fan. The night from 24 to 25
November 2026 reached −2.0 °C, still above the −3.0 °C that `0x4c` sets for
Feuchte-WT, the mode `0x7b` selects, and the defroster stayed off. So while the
device is there and answering polls, nothing in the recordings shows it heating,
and the register map holds no register for that state.

The panel's message log names the shape such a register takes: on 2024-08-12 at
20:35 it recorded *Fehler am Eingang — TempFromBusDEFR*, a temperature the
defroster reports over the bus. When it next comes on it will most likely report
through a register that is not in the table yet. The decoder stops at the first unknown register and loses the
rest of that frame, but it counts the event:

```promql
sum by (register) (increase(climos_unknown_registers_total[1h])) > 0
```

The missing width can then be derived from the next restart dump, because the
ids ascend there and the packet length fixes every width.

## Summer ventilation, and why there is no bypass register

This unit has no bypass flap. Free cooling is done differently, and the manual
calls it *Sommerlüftung ohne Bypass*: the exhaust fan is switched off, so the
extract air stops giving its heat to the supply air, and it is switched back on
for two minutes every hour to re-read the temperatures and check whether the
conditions still hold.

The switching condition is written out in the manual in terms of the sensor
numbers, and the panel holds the three parameters it needs:

```
active when   T1 < T3   and   T1 > t_aul_min   and   T3 > t_som + H_som
```

| Parameter   | Panel    | Register | Value on the wire |
| ----------- | -------- | -------- | ----------------- |
| `t_som`     | 24.0 °C  | `0x41`   | 240               |
| `H_som`     | 1.0 °C   | `0x43`   | 10                |
| `t_aul_min` | 13.0 °C  | `0x49`   | 130               |

`0x43` is certain, because it moved from 5 to 10 in the recording at the moment
the hysteresis was changed from 0.5 °C to 1.0 °C on the panel. `0x41` and `0x49`
are matched by value against the same screen rather than by a change, so they
are one step weaker.

For twelve recordings the function never ran, and the reason was not the
threshold. The panel has two boxes: *Sommerlüftung möglich*, which was ticked all
along because the device has no flap, and *Sommerlüftung aktiv*, which was not.
Ticking the second one on 2026-09-12 at 19:46 turned it on, and the bus shows
what happened:

- `0x1b` went from `0x0073` to `0x00f3`, which is bit 7 of its low byte. The
  register appears only in the restart dump and holds no number, so it is read as
  the block of feature releases with that bit freeing the summer ventilation.
- `0x1a`, the status word, went from 13 to 37 and stayed there.
- The supply air fell to the outdoor air. Recovery had sat between 0.80 and 0.91
  all afternoon; within half an hour of the change it read 0.45 and then 0.10.

That last line is the one that matters, because it is measured downstream of
every reading above: with the exhaust fan stopped, the heat exchanger no longer
transfers anything, and the house gets outdoor air at outdoor temperature. Before
the change the unit was warming 17 °C outdoor air to 25 °C while the rooms stood
at 27 °C, and it did that for 89 % of the preceding thirty days.

## Writing to the bus

Nothing here writes to the bus; the exporter only listens. But the recordings
answer part of the question of whether one could, so it is written down.

Changing the operating mode is a single frame to the register space. These were
built from the CRC routine alone and then checked against the bytes captured
while the modes were selected on the panel on 2026-09-12 — they match exactly:

| Mode         | Frame                                 |
| ------------ | ------------------------------------- |
| fan stage 1  | `01 00 85 03 7c 1d 28 00 01`          |
| fan stage 2  | `01 00 85 03 1f 2d 28 00 02`          |
| fan stage 3  | `01 00 85 03 3e 3d 28 00 03`          |
| boost        | `01 00 85 03 d9 4d 28 00 04`          |
| away         | `01 00 85 03 f8 5d 28 00 05`          |
| automatic    | `01 00 85 03 9b 6d 28 00 06`          |

The frame carries a target address and no source, no authentication and no
sequence number, so nothing in it distinguishes a frame of ours from one of the
master's.

Anyone may write to `0x0100`. The ESPHome component in
[IggePop/esphome-climos200](https://github.com/IggePop/esphome-climos200) does:
nobody answers the broadcast poll `01 FF 84 00`, about every 9 s, the bus then
stays silent for about 158 ms, and a frame sent into that window is taken by the
master like one from the panel, without registering as a second panel. It has
set the operating mode (`0x28`), t_som (`0x41` together with `0x1b`), the summer
ventilation release (bit 7 of `0x1b`), fan stages 1 and 3 (`0x2e`, `0x30`), the
boost duration (`0x3b`), the frost protection mode (`0x7b`), the weekly schedule
(at most six registers per frame, like the panel), the unit on and off (`0x07`)
and date and time (`0x01`, `0x02`), and the panel showed each new value. That
fits the order on the bus: the mode frame appears before the master polls the
fan slave and publishes `0x27` and `0x29`. The recordings here have no
timestamps, so the silent window cannot be checked against them.

The predecessor generation was tried and supplies the failure modes.
Transmitting works: an Arduino answered the startup scan at `0x0103`, was
accepted and received the master's complete register push. Being accepted turned
out not to be enough — after the configuration the master never polled it again.
Registering at `0x0113` was worse: the master went on to configure `0x0112`, got
no answer, and all traffic on the bus stopped. What did work there was a man in
the middle, an AVR relaying every frame between master and panel, setting the
change flag in the panel's answer and editing the fan stage in the record that
followed. Two people independently concluded that the old bus cannot be driven
from outside at all.

This unit is not that generation — the mode frames above are real writes to
`0x0100` captured from the panel, a mechanism the old bus did not have — so the
verdict does not transfer. The failure mode does: a wrong answer at the wrong
address takes the whole bus down, not just the injected frame.

### The route the manufacturer provides

The other way, which the window after the broadcast poll makes unnecessary, is
a second control panel. The manual describes
connecting up to three control panels: they hang in parallel on the same X1
terminal, each is given an address of its own in Setup under *Mehrere
Bedienteile*, and every panel leaves the factory on address 1, so a second one
has to be readdressed before it joins the bus. Two panels on the same address
give a communication fault. And the sentence that matters: the operating mode of
the unit follows the last command given at *any* of the connected panels.

So a device that presents itself as the second or third panel is a configuration
the unit is built for, not an intrusion into one. The master would poll it of
its own accord, it would answer a poll with the change flag, and it would hand
over the record when the master asks for it. It explains why the forum attempts
failed where this might not: their generation had no second panel to be.

Three addresses in the scan range answer nothing today, which is where such a
device would sit — but it has to be there at the right moment. The master scans
the address range only while it starts up. On a day without a restart it polls
`0x0104`, `0x0108`, `0x0109` and the broadcast address, and nothing else is
touched at all, so a device that joins the bus later is never asked. It has to
answer the startup scan to enter the rotation.

Once in it, the rotation is quick. Over 2026-09-11 the panel was polled 434 152
times, every 199 ms, the defroster every 241 ms and the fan slave every 264 ms,
in a repeating cycle. That is also the delay between pressing something on the
panel and the bus hearing about it, because a device speaks only when asked: up
to one full interval before it can report at all. What follows is immediate —
when the fan stage was changed on 2026-09-12, the master published the new value
in the very next frame after the poll it came in on.

### What stands in the way on this adapter

- The first two bytes have to carry the marker; the devices ignore a frame where
  only the first does. On this adapter that means mark parity for two bytes and
  space for the rest, with the USB round trip of each switch sitting in the gap,
  and whether the receivers tolerate that gap is untested. The ESPHome component
  avoids the question by generating the frames bit by bit with the ESP32's RMT
  peripheral instead of its UART.
- The bus is busy: 443 bytes a second, of 872 that 9600 baud can carry at eleven
  bits per character. How long the gaps are does not show in a recording, because
  the idle line leaves no bytes. A sender has to wait for a gap rather than
  transmit blind, or it collides with a poll; the silence after the broadcast
  poll is the gap that holds.

 A staged way to find out, each step observable and reversible: off the bus
first, against a second adapter or a logic analyser, to see that the sequence
really produces two characters with the ninth bit set and the rest without,
which risks nothing at all; then on the bus, write the mode that is already set,
which is a no-op if it is accepted and equally a no-op if it is not; then the
mode that is wanted. `climos_error_code`, the panel's message log and a dip in
`climos_frames_total` are what a collision or a rejected write would show up in.

Most of what one would write for is reachable without the bus at all. The 0-10 V
input carries the fan setpoint one to one, the unit takes any number of
potential-free buttons for the boost, and away is a fan stage 1 running `0x3c`
minutes of every hour, which a cycling setpoint reproduces once the interval is
known. What stays out of reach that way is selecting an operating mode, which is
the one thing a second control panel would be for.

## Restarts

A restart is recognisable by the address scan across `0x0102` … `0x010c`,
followed by the complete register dump. Two kinds occur:

- **Orderly shutdown.** `0x08` goes to 0, then `0x1d` reports 0 four times over
  six seconds, then silence. That is what happened on 2026-08-05: the unit ran
  for 7 h 40 from the start of the recording, stood still from 09:39 to 19:53,
  and ran on afterwards. 13 h 46 of runtime plus 10 h 14 of standstill make
  exactly 24 h.
- **Brownout.** On 2026-08-06 around 00:15 traffic was still normal 1.6 s
  beforehand, there is no shutdown sequence, `0x55` reads 80 in the restart
  dump, and two complete address scans follow seven seconds apart.

Each recording runs from midnight to midnight UTC, which is 02:00 local time in
summer and 01:00 in winter, and they join without a gap. Since the stream carries
no timestamp, a recording is dated through `0x3e`, which ticks down once per
running minute, and through `0x26` where `0x3e` stands at zero or is reset.

## What the manufacturer documents

Zehnder's help centre carries a section on the Paul units that covers a few of
the things guessed at here. The pages sit behind Cloudflare but the help centre
API serves them:

- [Störungsübersicht](https://zehnder-systems-de.zendesk.com/hc/de/articles/4409019411345)
  lists every fault the panel can show, for the LED unit as an LED pattern and
  for the TFT as text: sensor faults 1 to 4, supply air too cold, outdoor air too
  cold for longer than 30 minutes, fan 1 and fan 2 reporting no speed, bypass
  without an end position, communication faults for the fan slave, the defroster,
  the heater, a general one and one for the control unit, plus a numeric
  `092` for "no communication between the master board and the TFT panel". Those
  are the names to expect once `0x0e` ever leaves zero, and they match the
  wording in this unit's own message log.
- [Zeitautomatik](https://zehnder-systems-de.zendesk.com/hc/de/articles/4409557287825)
  describes the weekly programme from the operator's side and corroborates the
  reading of `0x64` – `0x78` independently: a quarter hour slot takes one of
  exactly four states — fans stopped, reduced, nominal, intensive — which is two
  bits, and the panel edits the days in the groups Mo-Fr and Sa-So, which is
  precisely the split the registers show.
- [Beiträge allgemein Paul](https://zehnder-systems-de.zendesk.com/hc/de/sections/15868648209821)
  is the section those sit in, seventeen articles including one per fault and one
  on resetting the filter runtime.

What the manufacturer does not document is this bus. Paul's service declined to
release the protocol to the people who asked for it, and a Loxone support ticket
came back with the statement that the RS-485 interface serves internal
diagnostics and is not approved for third parties. Everything above is
reconstructed, and the controller boards are not even Paul's own — they come
from KD Elektroniksysteme.

Zehnder's fault list carries a caveat that does not apply here: it says the duct
a sensor number sits in depends on whether the unit is the LINKS or the RECHTS
variant. That is written for the range as a whole. The CLIMOS manual names T1 as
the outdoor air and T3 as the extract air with no reference to the form, and the
form only mirrors which duct connection sits where. T2 and T4 are the remaining
two by elimination, each being the far end of the air path its odd numbered
partner starts: T1 to T2 across the supply side, T3 to T4 across the exhaust
side. The energy balance rules out the alternative reading, which would put the
exhaust air at 5.5 °C while the outdoor air was 21 °C.

That matters for fault handling rather than for the values: a panel message
naming *Sensor 2* points at `0x81`, and looking at `0x82` would send the search
to the wrong sensor.

## Open points

- **`0x44`.** Sits between 136 and 141, about two units higher in winter than in
  summer, is exactly constant within a day and does not react to the fan
  setpoint and not to a boost pressed on the panel either, although the fan
  audibly and measurably ramps for that one, which rules out anything air
  related. After a start it climbs from
  10 and decelerates as it goes: 127 after four minutes, 136 after twenty-two,
  137 only after five hours. That is a heavily filtered measurement approaching
  a value, not an actuator being driven. It is exported raw as
  `climos_register{register="0x44"}`.

  The climb also settles how the byte is read. It passes 127 and 128 without a
  break, so the register is unsigned; sign extension would turn that step into a
  jump from 127 to −128.

  One candidate comes out of what these units do that their competitors do not:
  they hold the set air volume constant as the filters load, which the passive
  house certificate for the Novus 450 lists as automatic volume flow balance and
  the comparable Zehnder does not have. A controller doing that carries an
  estimate of the resistance it is working against, and such an estimate settles
  after a start, stays put over a day, drifts with the season and ignores the
  setpoint, because it describes the duct rather than the demand. That fits
  every observation above except one: a resistance estimate should creep as the
  filter loads, and `0x44` is exactly constant within a day.
- **The filter overrun counter.** The panel counts how far the interval has
  been exceeded, but no register moved while the filter was overdue on
  2026-11-14. `0x3f` reaches the bus only in the restart dump, so a restart
  during an overdue phase is what would show whether it is that counter.
- **`0x3a`** = 100. It was read as the filter interval until the panel showed
  that interval to be 160 days, which is `0x3d`. What `0x3a` counts is open. The
  panel keeps one counter this document has no register for — how far the filter
  interval has been exceeded — but `0x3f` at 11 days fits that better than 100
  does.
- **Which register reports the fan's actual output.** `0x55` is the 0-10 V input
  and stays put while a boost from the panel drives the draw from 18 W to 95 W,
  so something must carry it, and nothing in the map moves with it. The fan
  slave carries a Hall sensor, so the speed is measured inside the device, and
  on the predecessor its status byte reported whether the target speed had been
  reached.
- **What the rest of `0x1b` releases.** Bit 7 frees the summer ventilation. The
  remaining bits of `0x0073` are unread, and the panel offers a post-heater and
  an EWT damper that are not fitted here, which is where the others most likely
  belong.
- **`0x56` and `0x60`** both hold 22.0 °C. They were read as the bypass
  temperature and then as the summer ventilation threshold; the panel shows that
  threshold to be 24.0 °C in `0x41`, so both readings were wrong and what these
  two carry is open.
- **Which register carries the defroster's state and its bus temperature.** The
  node answers every poll, but nothing it sends changes while it is idle. With
  `0x7b` at Feuchte-WT the threshold is most likely `0x4c` = −3.0 °C. The
  coldest night since 2026-02-21, 24 to 25 November 2026, reached −2.0 °C in
  Prometheus and −1.5 °C on the bus; the draw stayed below 100 W and no unknown
  register appeared. A day below −3 °C is still to come.
- **The read buffer in `reader.go`** grows without bound as long as no frame can
  be extracted. It does not happen in the recordings, because a unit without
  power delivers no bytes at all.

## Sources

The manual is the manufacturer's own and describes this device. Everything
attributed above to the predecessor generation, to Paul's service or to other
owners comes from the threads below it; none of those describes this unit. The
ESPHome component does: the same model on the same bus version.

- [IggePop/esphome-climos200](https://github.com/IggePop/esphome-climos200) and
  issue [#120](https://github.com/chr-fritz/climos-exporter/issues/120) — an
  ESPHome component on a CLIMOS F 200 with bus version 1.7.1 that reads and
  transmits. It is the source for the ninth bit on both address bytes, the time
  frame, the delivery receipts, writing in the silence after the broadcast poll,
  the full dump request, and the meaning of `0x03`, `0x07`/`0x08`, `0x27`,
  `0x62`, `0x7b`, `0x89` – `0x8d` and the bit order of the weekly schedule. Each
  of those that the recordings here can show is checked against them above.

- **Betriebsanleitung CLIMOS F 200, Version 2.0_03/2019**, PAUL Wärmerückgewinnung
  GmbH, 64 pages, served from Zehnder's media library as
  [HyzMFCuC](https://zehnder.picturepark.com/v/HyzMFCuC). It is the source for the
  sensor numbering, the summer ventilation and its switching condition, the frost
  protection modes, the boost and away definitions, the filter interval range,
  the analog characteristic, the constant volume flow, the wiring of the bus and
  the addressing of further control panels. Its own legal notice
  reserves republication, so it is named here rather than committed: a share link
  can expire, and the title and version above are what finds it again.

- [Neues Plugin ComfoAir (KWL Wohnraumlüftung Zehnder, Paul, Wernig)](https://knx-user-forum.de/forum/supportforen/smarthome-py/31291-neues-plugin-comfoair-kwl-wohnrauml%C3%BCftung-zehnder-paul-wernig)
  — the ComfoAir RS-232 plugin on pages 1 to 5, then from page 6 on the RS-485
  reverse engineering of the Novus 300 and Focus 200: the nine bit framing, the
  frame format and its XOR checksum, the poll and change handshake, the
  registration experiments, and the six versions of `Paul_Novus300_RS485.xlsx`.
- [Neues Modul für ComfoAir, Paul Santos und Lüftungen mit kompatibler Steuerung](https://forum.fhem.de/index.php?topic=23373.15)
  — the FHEM side of the ComfoAir protocol, including the bypass byte and the
  readings those units expose; it also names RS-485 as the other line.
- [Integration KWL Paul Novus 300](https://www.loxforum.com/forum/german/software-konfiguration-programm-und-visualisierung/14821-integration-kwl-paul-novus-300)
  — the 1.7 V to 10 V characteristic from an owner, the terminals for the analog
  input and the external enable, and Loxone's support answer on the RS-485
  interface.
- [Steuerung der PAUL Wohnraumlüftung über KNX](https://knx-user-forum.de/forum/%C3%B6ffentlicher-bereich/knx-eib-forum/15749-steuerung-der-paul-wohnrauml%C3%BCftung-%C3%BCber-knx)
  — Paul's answers on what the analog input can and cannot do, and on the
  emergency programme without a control panel.
- [Lüftungsanlage Paul Novus (F) 450 oder Zehnder ComfoAir 550](https://knx-user-forum.de/forum/%C3%B6ffentlicher-bereich/geb%C3%A4udetechnik-ohne-knx-eib/821295-l%C3%BCftungsanlage-paul-novus-f-450-oder-zehnder-comfoair-550)
  — the constantflow comparison and the passive house certificates behind it.
- [Reparatur Elektronik Paul Thermos Lüftungsgeräte](https://www.haustechnikdialog.de/Forum/t/234416/Reparatur-Elektronik-Paul-Thermos-Lueftungsgeraete)
  — not reachable; the site answers every request with HTTP 403.
- [Protokollbeschreibung ComfoAir](http://www.see-solutions.de/sonstiges/Protokollbeschreibung_ComfoAir.pdf)
  — the specification the ComfoAir implementations are built from.
