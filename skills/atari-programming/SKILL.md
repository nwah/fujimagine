---
name: atari-programming
description: Making good Atari 8-bit programs - choosing a graphics mode, sprites (player/missile), display list and vertical blank interrupts, colour, sound, joystick, keyboard, speed. Read before designing the screen or writing game code.
---

# Programming the Atari

Tested examples are in `.agents/skills/atari-programming/examples/`. Start from them rather than from memory:

- `sprites.c`, `sprites_irq.s`: player/missile graphics, joystick, collisions, sound, vertical blank
- `charset.c`, `charset_dli.s`: own characters, display list interrupt for more colours
- `bitmap.c`: bitmap screen, fast pixels and lines

## Choosing a screen

| GRAPHICS | ANTIC | Size | Colours | Good for |
|---|---|---|---|---|
| 0 | 2 | 40x24 text | 1 hue, 2 shades | text, menus, tools |
| 1, 2 | 6, 7 | 20x24, 20x12 text | 5 | titles, scores |
| 12, 13 | 4, 5 | 40x24, 40x12 characters | 5, 4 per character | **most games**: tiles, 960 bytes |
| 7 | D | 160x96 | 4 | simple drawings |
| 15 | E | 160x192 | 4 | pictures, plots; 8K and slow to redraw |
| 8 | F | 320x192 | 1 hue, 2 shades | charts, line art |
| 9, 10, 11 | F | 80x192 | 16 shades, 9 colours, 16 hues | shaded pictures |

`_graphics(n)` takes BASIC's numbers; add 16 for no text window. It returns a handle, negative on
error; the usual cause is too little reserved memory (`__RESERVED_MEMORY__`, see `atari-build`). The screen starts at `OS.savmsc`, the display list at `OS.sdlst`.

For movement use player/missile sprites and redefined characters. Redrawing a bitmap every frame is
too slow: a frame is about 29,800 cycles (NTSC), and the screen's own DMA takes up to a third.

## Hardware rules

- **Shadow registers**: set colours through `OS.pcolr0-3`, `OS.color0-4`, `OS.gprior`, `OS.chbas`,
  `OS.sdmctl`, `OS.sdlst`; the OS copies them to the chips each frame. Write the chips
  (`GTIA_WRITE`, `ANTIC`) directly only for what has no shadow, or in a display list interrupt.
- **Alignment**: a character set needs 1K (GRAPHICS 0, 12) or 512 bytes (GRAPHICS 1); player/missile
  memory 2K for single-line and 1K for double-line resolution. A display list must not cross 1K and
  screen data must not cross 4K without a new load address in the display list.
- **Colour** is hue * 16 + brightness (even numbers). Hues: 0 grey, 1 gold, 2 orange, 3 red,
  4 pink, 5 purple, 7-9 blue, 10-11 blue-green, 12-13 green, 14 yellow-green, 15 tan.
- **Timing**: wait for a change of `OS.rtclok[2]` once per game step. It ticks 60 times a second on
  NTSC, 50 on PAL. Never time with empty loops.
- **Vertical blank**: move sprites and scroll in the deferred vertical blank or right after the
  clock ticks, so that nothing tears. Install with SETVBV, not by poking the vector.
- **Attract mode** dims the screen after 9 minutes without a key: set `OS.atract = 0` each frame in
  joystick games.
- The hardware has 4 players and 4 missiles, 8 and 2 pixels wide. The missiles can form a fifth.

## Input

- Joystick: `OS.stick0` is 15 at rest; bits 0-3 are up, down, left, right, 0 when pressed.
  `OS.strig0` is 0 while fire is held. Ports 0 and 1 only on XL and XE machines.
- Keys: `kbhit()`, then `cgetc()`. Arrow keys need CTRL ($1C-$1F); also accept them without
  (`-`, `=`, `+`, `*`). `cgetc()` clears the inverse bit of the cell under the text cursor; park it
  with `gotoxy()` on a plain cell. For held keys read `OS.ch` and `POKEY_READ.skstat`.
- START, SELECT, OPTION: `GTIA_READ.consol & 7`; bits 0, 1, 2 are 0 while pressed. Act on the press,
  not on the state.
- Hide the text cursor with `cursor(0)` or `OS.crsinh = 1`.

Always support the joystick in games, and show the controls on the title screen.

## Sound

`_sound(voice, pitch, distortion, volume)`: voices 0-3, distortion 10 for clear tones and 8 for
noise, volume 0-15. Count frames and set volume 0 to end it. Network and disk use reset POKEY:
silence the voices before and set them again after. `OS.soundr = 0` mutes the loading noise.

## What makes it good

- A title with the name, the controls and "PRESS START OR FIRE"; a way to play again.
- Colours picked on purpose: dark background, one bright accent; not the default blue.
- Instant reaction to input, some sound for every event, a visible score.
- Rising difficulty that starts easy. Test limits: screen edges, zero lives, the score's width.
- Never return from `main`.
