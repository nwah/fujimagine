#include <string.h>
#include <atari.h>

#include "panel.h"
#include "screen.h"

static ScreenLayer drawing;

void screen_init(void)
{
    /* Keeps the OS from drawing its own cursor over ours. */
    OS.crsinh = 1;
    screen_select(LAYER_BACK);
    screen_clear();
    screen_select(LAYER_PANEL);
    screen_clear();
    panel_init();
    /* Only now, or the screen would turn black until the panel covers it. The
       text takes its luminance from COLOR1, hidden until it is faded in, and its
       hue from the background, COLOR2; COLOR4 is the border. */
    OS.color1 = 0x00;
    OS.color2 = 0x00;
    OS.color4 = 0x00;
}

void screen_select(ScreenLayer layer)
{
    drawing = layer;
}

void screen_clear(void)
{
    memset(screen_row(0), CODE_BLANK, SCREEN_ROWS * SCREEN_COLS);
}

uint8_t *screen_row(uint8_t row)
{
    uint8_t *base;

    base = drawing == LAYER_BACK ? panel_back : (uint8_t *) OS.savmsc;
    return base + row * SCREEN_COLS;
}

uint8_t screen_code(uint8_t value)
{
    value &= 0x7F;
    if (value < 0x20)
        return value + 0x40;
    if (value < 0x60)
        return value - 0x20;
    return value;
}

void screen_field(uint8_t col, uint8_t row, uint8_t width, const uint8_t *text,
                  uint8_t length, ScreenAttr attr)
{
    uint8_t *cell;
    uint8_t pos;

    if (row >= SCREEN_ROWS || col >= SCREEN_COLS)
        return;
    if (width > SCREEN_COLS - col)
        width = SCREEN_COLS - col;
    cell = screen_row(row) + col;
    for (pos = 0; pos < width; ++pos)
        cell[pos] = (pos < length ? screen_code(text[pos]) : CODE_BLANK) | attr;
}

void screen_string(uint8_t col, uint8_t row, const char *text, ScreenAttr attr)
{
    uint8_t length;

    length = strlen(text);
    screen_field(col, row, length, (const uint8_t *) text, length, attr);
}

void screen_title(const uint8_t *name, uint8_t length)
{
    screen_field(0, 0, SCREEN_COLS, (const uint8_t *) "FUJIMAGINE", 10, ATTR_INVERSE);
    if (length != 0 && length < SCREEN_COLS)
        screen_field(SCREEN_COLS - length, 0, length, name, length, ATTR_INVERSE);
}
