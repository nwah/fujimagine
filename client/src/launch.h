/* The screen shown before a build is booted. */

#ifndef LAUNCH_H
#define LAUNCH_H

#include <stdint.h>

/* Draw the screen, then wait a few seconds or for RETURN. */
void launch_show(uint8_t has_help, const uint8_t *name, uint8_t length);

#endif /* LAUNCH_H */
