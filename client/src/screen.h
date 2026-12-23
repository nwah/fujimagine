/* Drawing straight into one of the two 40x24 text layers. */

#ifndef SCREEN_H
#define SCREEN_H

#include <stdint.h>

typedef enum
{
    SCREEN_COLS = 40,
    SCREEN_ROWS = 24
} ScreenSize;

typedef enum
{
    LAYER_PANEL,
    LAYER_BACK
} ScreenLayer;

/* Bit 7 of a screen code shows it in inverse video. */
typedef enum
{
    ATTR_NORMAL = 0x00,
    ATTR_INVERSE = 0x80
} ScreenAttr;

/* Screen codes of ATASCII graphics and the block cursor. */
typedef enum
{
    CODE_BLANK = 0x00,
    CODE_BALL = 0x54,
    CODE_CURSOR = 0x80
} ScreenCode;

void screen_init(void);
/* Where everything below draws from now on. */
void screen_select(ScreenLayer layer);
void screen_clear(void);
uint8_t *screen_row(uint8_t row);
uint8_t screen_code(uint8_t value);

/* Fill width cells with text, clipped or padded with blanks. */
void screen_field(uint8_t col, uint8_t row, uint8_t width, const uint8_t *text,
                  uint8_t length, ScreenAttr attr);

/* Draw a C string, clipped at the right edge. */
void screen_string(uint8_t col, uint8_t row, const char *text, ScreenAttr attr);

/* The inverse title bar, with an optional name flush right. */
void screen_title(const uint8_t *name, uint8_t length);

#endif /* SCREEN_H */
