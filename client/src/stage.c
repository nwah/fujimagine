#include <atari.h>

#include "panel.h"
#include "screen.h"
#include "stage.h"
#include "system.h"

typedef enum
{
    SHADE_HIDDEN = 0x00,
    SHADE_STEP = 0x02,
    SHADE_FULL = 0x0E
} Shade;

typedef enum
{
    WELCOME_ROW = 1,
    HINT_ROW = 3,
    TEXT_COL = 2
} WelcomeLayout;

static uint16_t begun_at;
static uint8_t has_moved;

static void wait_since(uint16_t start, uint16_t ticks)
{
    while (system_ticks() - start < ticks)
        ;
}

void stage_begin(void)
{
    begun_at = system_ticks();
}

void stage_hide(void)
{
    OS.color1 = SHADE_HIDDEN;
}

void stage_show(uint8_t offset)
{
    uint8_t shade;

    /* READY stays long enough to be seen before it first moves. */
    if (!has_moved)
    {
        wait_since(begun_at, TICKS_READY);
        has_moved = 1;
    }
    panel_slide(offset);
    if (offset == STAGE_CHAT || OS.color1 != SHADE_HIDDEN)
        return;
    for (shade = SHADE_STEP; shade <= SHADE_FULL; shade += SHADE_STEP)
    {
        OS.color1 = shade;
        wait_since(system_ticks(), TICKS_FADE);
    }
}

void stage_welcome(void)
{
    stage_hide();
    screen_select(LAYER_BACK);
    screen_clear();
    screen_string(TEXT_COL, WELCOME_ROW, "Welcome to Fujimagine", ATTR_NORMAL);
    screen_string(TEXT_COL, HINT_ROW, "Start typing your idea or ESC for menu", ATTR_NORMAL);
}
