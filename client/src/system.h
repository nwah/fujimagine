/* Time and leaving the program. */

#ifndef SYSTEM_H
#define SYSTEM_H

#include <stdint.h>

/* Frame counts, at about 55 a second to sit between NTSC and PAL. */
typedef enum
{
    TICKS_FADE = 4,
    TICKS_SPIN = 8,
    TICKS_SECOND = 55,
    TICKS_READY = 60,
    TICKS_LAUNCH = 220,
    TICKS_RETRY = 275,
    TICKS_PING = 1650,
    TICKS_LOST = 4950
} Ticks;

/* The low 16 bits of the OS frame counter. */
uint16_t system_ticks(void);

/* Whether a key is waiting. In atari/key.s. */
uint8_t system_has_key(void);

/* Waits for a key; returns its ATASCII code. In atari/key.s. */
char system_key(void);

/* Cold start, booting the build now on D1:. Close the link first. */
void system_run_build(void);

#endif /* SYSTEM_H */
