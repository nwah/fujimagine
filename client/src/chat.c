#include <string.h>

#include "chat.h"
#include "input.h"
#include "proto.h"
#include "screen.h"

typedef enum
{
    CHAT_TOP = 1,
    STATUS_ROW = 19,
    INPUT_TOP = 20,
    TEXT_COL = 2,
    TEXT_WIDTH = 38,
    NAME_MAX = 24,
    READY_ROW = 1,
    PROMPT_TOP = 2,
    PROMPT_NOTICE_ROW = 6
} ChatLayout;

static uint8_t name_text[NAME_MAX];
static uint8_t name_length;
static uint8_t status_text[TEXT_WIDTH];
static uint8_t status_length;
static uint8_t status_state;
static uint8_t line_count;
static uint8_t last_who;
static uint8_t page_back;
static uint8_t older_pages;
static uint8_t spin_step;
/* Whether the key hints were drawn for an empty input. */
static uint8_t hint_empty;
static uint16_t build_number;

void chat_reset(void)
{
    status_state = STATE_IDLE;
    status_length = 0;
    build_number = 0;
    page_back = 0;
    older_pages = 0;
}

uint8_t chat_is_prompt(void)
{
    return name_length == 0;
}

static void draw_prompt(void)
{
    screen_clear();
    screen_string(TEXT_COL, READY_ROW, "READY", ATTR_NORMAL);
    chat_draw_input();
}

void chat_draw_ready(void)
{
    screen_select(LAYER_PANEL);
    name_length = 0;
    draw_prompt();
}

void chat_show(uint8_t back, uint8_t more, const uint8_t *name, uint8_t length)
{
    uint8_t was_prompt;

    was_prompt = chat_is_prompt();
    page_back = back;
    older_pages = more;
    name_length = length < NAME_MAX ? length : NAME_MAX;
    memcpy(name_text, name, name_length);
    line_count = 0;
    last_who = WHO_BLANK;

    screen_select(LAYER_PANEL);
    if (chat_is_prompt())
    {
        /* Clearing a prompt that is already there would make it blink. */
        if (was_prompt)
        {
            chat_notice(0, 0);
            chat_draw_input();
        }
        else
            draw_prompt();
        return;
    }
    screen_clear();
    screen_title(name_text, name_length);
    chat_draw_status();
    chat_draw_input();
    chat_draw_help();
}

void chat_line(uint8_t who, const uint8_t *text, uint8_t length)
{
    uint8_t row;
    uint8_t marker;
    uint8_t *cell;

    if (chat_is_prompt())
        return;
    screen_select(LAYER_PANEL);
    if (who > WHO_BLANK)
        who = WHO_SYSTEM;
    if (line_count < CHAT_ROWS)
    {
        row = CHAT_TOP + line_count;
        ++line_count;
    }
    else
    {
        row = CHAT_TOP + CHAT_ROWS - 1;
        memmove(screen_row(CHAT_TOP), screen_row(CHAT_TOP + 1),
                (CHAT_ROWS - 1) * SCREEN_COLS);
    }

    marker = CODE_BLANK;
    if (who != last_who)
    {
        if (who == WHO_YOU)
            marker = screen_code('>');
        else if (who == WHO_AGENT)
            marker = CODE_BALL;
        else if (who == WHO_SYSTEM)
            marker = screen_code('*');
    }
    last_who = who;
    if (who == WHO_BLANK)
        length = 0;

    cell = screen_row(row);
    cell[0] = marker;
    cell[1] = CODE_BLANK;
    screen_field(TEXT_COL, row, TEXT_WIDTH, text, length,
                 who == WHO_YOU ? ATTR_INVERSE : ATTR_NORMAL);
}

void chat_set_status(uint8_t state, const uint8_t *text, uint8_t length)
{
    status_state = state;
    status_length = length < TEXT_WIDTH ? length : TEXT_WIDTH;
    memcpy(status_text, text, status_length);
}

void chat_set_build(uint16_t number)
{
    build_number = number;
}

static ScreenAttr status_attr(void)
{
    if (chat_is_waiting() || status_state == STATE_READY)
        return ATTR_INVERSE;
    return ATTR_NORMAL;
}

static uint8_t status_glyph(void)
{
    static const uint8_t spinner[] = { '|', '/', '-', '\\' };

    switch (status_state)
    {
    case STATE_WORKING:
        return spinner[spin_step & 3];
    case STATE_QUESTION:
    case STATE_PLAN:
        return '?';
    case STATE_READY:
        return '!';
    case STATE_FAILED:
        return 'X';
    default:
        return ' ';
    }
}

void chat_draw_status(void)
{
    uint8_t glyph;
    ScreenAttr attr;

    if (chat_is_prompt())
        return;
    screen_select(LAYER_PANEL);
    glyph = status_glyph();
    attr = status_attr();
    screen_field(0, STATUS_ROW, TEXT_COL, &glyph, 1, attr);
    screen_field(TEXT_COL, STATUS_ROW, TEXT_WIDTH, status_text, status_length, attr);
}

void chat_notice(const uint8_t *text, uint8_t length)
{
    uint8_t row;

    screen_select(LAYER_PANEL);
    row = chat_is_prompt() ? PROMPT_NOTICE_ROW : STATUS_ROW;
    screen_field(0, row, TEXT_COL, 0, 0, ATTR_NORMAL);
    screen_field(TEXT_COL, row, TEXT_WIDTH, text, length, ATTR_NORMAL);
}

void chat_animate(void)
{
    if (chat_is_prompt())
        return;
    screen_select(LAYER_PANEL);
    ++spin_step;
    screen_row(STATUS_ROW)[0] = screen_code(status_glyph()) | status_attr();
}

void chat_draw_input(void)
{
    const uint8_t *text;
    uint8_t *cell;
    uint8_t length;
    uint8_t line;
    uint8_t col;
    uint8_t top;
    uint16_t pos;

    screen_select(LAYER_PANEL);
    top = chat_is_prompt() ? PROMPT_TOP : INPUT_TOP;
    text = input_text();
    length = input_length();
    pos = input_top_line() * INPUT_WIDTH;
    for (line = 0; line < INPUT_ROWS; ++line)
    {
        cell = screen_row(top + line);
        cell[0] = CODE_BLANK;
        cell[1] = CODE_BLANK;
        for (col = 0; col < INPUT_WIDTH; ++col, ++pos)
        {
            if (pos < length)
                cell[TEXT_COL + col] = screen_code(text[pos]);
            else
                cell[TEXT_COL + col] = pos == length ? CODE_CURSOR : CODE_BLANK;
        }
    }
    /* The prompt has neither a marker nor key hints. */
    if (chat_is_prompt())
        return;
    screen_row(INPUT_TOP)[0] = screen_code(chat_is_waiting() ? '?' : '>');
    /* RETURN's hint depends on this, and redrawing on every key would be slow. */
    if (status_state == STATE_PLAN && (length == 0) != hint_empty)
        chat_draw_help();
}

/* Adds a key hint at col and returns the column for the next one. */
static uint8_t add_hint(uint8_t *bar, uint8_t col, const char *hint)
{
    uint8_t length;

    length = strlen(hint);
    if (col + length <= SCREEN_COLS)
        memcpy(bar + col, hint, length);
    return col + length + 2;
}

/* Composed first and drawn once, so the row does not blink. */
void chat_draw_help(void)
{
    uint8_t bar[SCREEN_COLS];
    uint8_t col;

    if (chat_is_prompt())
        return;
    screen_select(LAYER_PANEL);
    memset(bar, ' ', sizeof(bar));
    hint_empty = input_length() == 0;
    col = 0;
    /* All four hints do not fit, and RETURN's is the one that can be guessed. */
    if (!chat_has_build() || !chat_is_working())
        col = add_hint(bar, col,
                       status_state == STATE_PLAN && hint_empty ? "RETURN Build"
                                                                : "RETURN Send");
    if (chat_has_build())
        col = add_hint(bar, col, "START Run");
    if (chat_is_working())
        col = add_hint(bar, col, "SELECT Stop");
    add_hint(bar, col, "ESC Menu");
    screen_field(0, SCREEN_ROWS - 1, SCREEN_COLS, bar, SCREEN_COLS, ATTR_INVERSE);
}

uint8_t chat_page_back(void)
{
    return page_back;
}

uint8_t chat_has_older(void)
{
    return older_pages;
}

uint8_t chat_has_build(void)
{
    return build_number != 0;
}

uint8_t chat_is_working(void)
{
    return status_state == STATE_WORKING;
}

uint8_t chat_is_waiting(void)
{
    return status_state == STATE_QUESTION || status_state == STATE_PLAN;
}
