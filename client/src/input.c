#include "input.h"

static uint8_t text[INPUT_MAX];
static uint8_t length;

void input_add(uint8_t value)
{
    if (length >= INPUT_MAX)
        return;
    if ((value >= 0x20 && value <= 0x5F) || (value >= 0x61 && value <= 0x7A) || value == 0x7C)
    {
        text[length] = value;
        ++length;
    }
}

void input_delete(void)
{
    if (length != 0)
        --length;
}

void input_clear(void)
{
    length = 0;
}

uint8_t input_length(void)
{
    return length;
}

const uint8_t *input_text(void)
{
    return text;
}

uint8_t input_top_line(void)
{
    uint8_t cursor_line;

    cursor_line = length / INPUT_WIDTH;
    if (cursor_line < INPUT_ROWS)
        return 0;
    return cursor_line - (INPUT_ROWS - 1);
}
