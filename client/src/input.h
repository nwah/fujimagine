/* The text being typed. The cursor is always at its end. */

#ifndef INPUT_H
#define INPUT_H

#include <stdint.h>

typedef enum
{
    INPUT_MAX = 240,
    INPUT_WIDTH = 38,
    INPUT_ROWS = 3
} InputLimit;

/* Ignores characters outside the protocol's set and anything past INPUT_MAX. */
void input_add(uint8_t value);
void input_delete(void);
void input_clear(void);
uint8_t input_length(void);
const uint8_t *input_text(void);

/* First wrapped line to show, so the cursor's line stays in the box. */
uint8_t input_top_line(void);

#endif /* INPUT_H */
