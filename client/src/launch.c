#include <string.h>
#include <atari.h>

#include "launch.h"
#include "screen.h"
#include "stage.h"
#include "system.h"

typedef enum
{
    HEADING_ROW = 7,
    NAME_ROW = 9,
    ADVICE_ROW = 13,
    NAME_MAX = 24
} LaunchLayout;

static void draw_centred(uint8_t row, const char *text)
{
    screen_string((SCREEN_COLS - strlen(text)) / 2, row, text, ATTR_NORMAL);
}

void launch_show(uint8_t has_help, const uint8_t *name, uint8_t length)
{
    uint8_t col;
    uint16_t start;

    stage_hide();
    screen_select(LAYER_BACK);
    screen_clear();
    screen_title(0, 0);
    draw_centred(HEADING_ROW, "Launching");
    if (length != 0)
    {
        if (length > NAME_MAX)
            length = NAME_MAX;
        col = (SCREEN_COLS - length) / 2;
        /* The bar first, for an inverse blank either side of the name. */
        screen_field(col - 1, NAME_ROW, length + 2, 0, 0, ATTR_INVERSE);
        screen_field(col, NAME_ROW, length, name, length, ATTR_INVERSE);
    }
    if (has_help)
    {
        draw_centred(ADVICE_ROW, "Press HELP in the app to return");
        draw_centred(ADVICE_ROW + 1, "to the editor and make changes.");
    }
    else
    {
        draw_centred(ADVICE_ROW, "Switch the Atari off and on");
        draw_centred(ADVICE_ROW + 1, "to return to the editor.");
    }
    screen_field(0, SCREEN_ROWS - 1, SCREEN_COLS, (const uint8_t *) "RETURN Start now", 16,
                 ATTR_INVERSE);

    stage_show(STAGE_MENU);

    /* Other keys are read and dropped. START is a console switch, not a key. */
    start = system_ticks();
    while (system_ticks() - start < TICKS_LAUNCH)
    {
        if (system_has_key() && system_key() == CH_ENTER)
            break;
    }
}
