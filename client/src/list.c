#include <string.h>

#include "link.h"
#include "list.h"
#include "proto.h"
#include "screen.h"

typedef enum
{
    ADDRESS_ROW = 2,
    INFO_ROW = 3,
    LIST_TOP = 5,
    PAGE_ROW = 21,
    NOTICE_ROW = 22,
    ADDRESS_COL = 14,
    INFO_MAX = 38,
    NAME_MAX = 30,
    /* The columns after the name, for the state word. */
    STATE_WIDTH = 9
} ListLayout;

static const char *const state_words[] = {
    "", "working", "question", "ready", "failed", "plan"
};

static uint8_t page_now;
static uint8_t page_total;
static uint8_t item_count;
static uint8_t items_seen;
static uint8_t selected;
static uint8_t info_text[INFO_MAX];
static uint8_t info_length;

static ScreenAttr row_attr(uint8_t item)
{
    return item == selected ? ATTR_INVERSE : ATTR_NORMAL;
}

static void highlight(uint8_t item, ScreenAttr attr)
{
    uint8_t *cell;
    uint8_t col;

    cell = screen_row(LIST_TOP + item);
    for (col = 0; col < SCREEN_COLS; ++col)
        cell[col] = (cell[col] & 0x7F) | attr;
}

static void draw_new_row(void)
{
    screen_field(0, LIST_TOP + item_count, SCREEN_COLS, (const uint8_t *) " + New app", 10,
                 row_attr(item_count));
}

/* Writes value in decimal and returns the position after it. */
static uint8_t *put_number(uint8_t *out, uint8_t value)
{
    if (value >= 100)
        *out++ = '0' + value / 100;
    if (value >= 10)
        *out++ = '0' + value / 10 % 10;
    *out++ = '0' + value % 10;
    return out;
}

/* Blank when there is only one page. */
static void draw_page_number(void)
{
    uint8_t label[12];
    uint8_t *end;

    memcpy(label, "page ", 5);
    end = put_number(label + 5, page_now + 1);
    *end++ = '/';
    end = put_number(end, page_total);
    screen_field(1, PAGE_ROW, SCREEN_COLS - 1, label, page_total > 1 ? end - label : 0,
                 ATTR_NORMAL);
}

/* The server's name, without the port that follows it. */
static void draw_address(void)
{
    const char *address;

    address = link_address();
    screen_string(1, ADDRESS_ROW, "Connected to ", ATTR_NORMAL);
    screen_field(ADDRESS_COL, ADDRESS_ROW, SCREEN_COLS - ADDRESS_COL,
                 (const uint8_t *) address, strrchr(address, ':') - address, ATTR_NORMAL);
}

static void draw_info(void)
{
    screen_field(1, INFO_ROW, SCREEN_COLS - 1, info_text, info_length, ATTR_NORMAL);
}

static void draw_help(void)
{
    /* The four codes first are ATASCII's arrows. */
    screen_field(0, SCREEN_ROWS - 1, SCREEN_COLS,
                 (const uint8_t *) "\x1C\x1D\x1E\x1F  RETURN Open  N New  ESC Back", 34,
                 ATTR_INVERSE);
}

static void blank_row(uint8_t row)
{
    screen_field(0, row, SCREEN_COLS, 0, 0, ATTR_NORMAL);
}

/* Writes over every row instead of clearing, so a refresh does not flicker. */
void list_start(uint8_t page, uint8_t pages, uint8_t count)
{
    uint8_t row;

    /* The selection survives a refresh of the same page. */
    if (page != page_now)
        selected = 0;
    page_now = page;
    page_total = pages != 0 ? pages : 1;
    item_count = count < LIST_ITEMS ? count : LIST_ITEMS;
    items_seen = 0;
    if (selected > item_count)
        selected = item_count;

    screen_select(LAYER_BACK);
    screen_title(0, 0);
    blank_row(ADDRESS_ROW - 1);
    draw_address();
    draw_info();
    blank_row(LIST_TOP - 1);
    draw_new_row();
    for (row = LIST_TOP + item_count + 1; row < PAGE_ROW; ++row)
        blank_row(row);
    draw_page_number();
    blank_row(NOTICE_ROW);
    draw_help();
}

void list_item(uint8_t state, const uint8_t *name, uint8_t length)
{
    uint8_t tail[STATE_WIDTH];
    const char *word;
    uint8_t row;
    uint8_t width;
    ScreenAttr attr;

    if (items_seen >= item_count)
        return;
    row = LIST_TOP + items_seen;
    attr = row_attr(items_seen);
    if (length > NAME_MAX)
        length = NAME_MAX;
    memset(tail, ' ', sizeof(tail));
    if (state <= STATE_PLAN)
    {
        word = state_words[state];
        width = strlen(word);
        memcpy(tail + STATE_WIDTH - 1 - width, word, width);
    }
    screen_select(LAYER_BACK);
    screen_field(0, row, 1, 0, 0, attr);
    screen_field(1, row, NAME_MAX, name, length, attr);
    screen_field(1 + NAME_MAX, row, STATE_WIDTH, tail, STATE_WIDTH, attr);
    ++items_seen;
}

uint8_t list_is_complete(void)
{
    return items_seen == item_count;
}

void list_info(const uint8_t *text, uint8_t length)
{
    info_length = length < INFO_MAX ? length : INFO_MAX;
    memcpy(info_text, text, info_length);
    screen_select(LAYER_BACK);
    draw_info();
}

static void select_item(uint8_t item)
{
    screen_select(LAYER_BACK);
    highlight(selected, ATTR_NORMAL);
    selected = item;
    highlight(selected, ATTR_INVERSE);
}

void list_up(void)
{
    if (selected != 0)
        select_item(selected - 1);
}

void list_down(void)
{
    if (selected < item_count)
        select_item(selected + 1);
}

void list_notice(const uint8_t *text, uint8_t length)
{
    screen_select(LAYER_BACK);
    screen_field(1, NOTICE_ROW, SCREEN_COLS - 1, text, length, ATTR_NORMAL);
}

uint8_t list_page(void)
{
    return page_now;
}

uint8_t list_pages(void)
{
    return page_total;
}

uint8_t list_selected(void)
{
    return selected;
}

uint8_t list_on_new(void)
{
    return selected == item_count;
}
