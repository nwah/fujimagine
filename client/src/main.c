/* Fujimagine: a terminal for an app-building agent on another computer. The
   server wraps, pages and keeps the state; this draws it and sends keys. */

#include <atari.h>
#include <fujinet-network.h>

#include "chat.h"
#include "input.h"
#include "link.h"
#include "list.h"
#include "prced.h"
#include "records.h"
#include "screen.h"
#include "stage.h"
#include "system.h"

/* CONSOL bits, which read 0 while held. */
typedef enum
{
    CONSOLE_START = 0x01,
    CONSOLE_SELECT = 0x02,
    CONSOLE_OPTION = 0x04,
    CONSOLE_ALL = 0x07
} ConsoleKey;

static uint8_t online;
static uint8_t more_waiting;
static uint8_t console_last;
static uint16_t last_received;
static uint16_t last_ping;
static uint16_t last_poll;
static uint16_t retry_from;
static uint16_t spin_from;
static uint16_t console_from;
/* Whether the back layer holds the offline screen. */
static uint8_t offline_shown;
/* What the greeting says is on show; kept while a connection has no view. */
static HelloView shows = HELLO_START;

/* Draws over itself, so a failed retry does not blink the screen. */
static void show_offline(LinkResult reason)
{
    uint8_t digit;

    screen_select(LAYER_BACK);
    if (!offline_shown)
    {
        stage_hide();
        screen_clear();
        offline_shown = 1;
    }
    screen_title(0, 0);
    screen_string(1, 8, "Can't reach the Fujimagine server", ATTR_NORMAL);
    screen_field(0, 10, SCREEN_COLS, 0, 0, ATTR_NORMAL);
    screen_field(0, 14, SCREEN_COLS, 0, 0, ATTR_NORMAL);
    if (reason == LINK_NO_HOST)
    {
        digit = '1' + link_slot();
        screen_string(1, 10, "No server name in host slot", ATTR_NORMAL);
        screen_field(29, 10, 1, &digit, 1, ATTR_NORMAL);
    }
    else
        screen_string(1, 10, link_address(), ATTR_NORMAL);
    screen_string(1, 12, "Is 'fujimagine serve' running?", ATTR_NORMAL);
    screen_field(0, SCREEN_ROWS - 1, SCREEN_COLS, (const uint8_t *) "RETURN Retry", 12,
                 ATTR_INVERSE);
    stage_show(STAGE_MENU);
    retry_from = system_ticks();
}

static void connect(void)
{
    LinkResult result;

    if (records_view() == VIEW_LIST)
        shows = HELLO_MENU;
    else if (records_view() == VIEW_CHAT)
        shows = chat_is_prompt() ? HELLO_PROMPT : HELLO_CHAT;

    if (offline_shown)
    {
        screen_select(LAYER_BACK);
        screen_string(1, 14, "Connecting...", ATTR_NORMAL);
    }
    result = link_open(CHAT_ROWS, LIST_ITEMS, shows);
    if (result != LINK_OK)
    {
        show_offline(result);
        return;
    }
    online = 1;
    more_waiting = 1;
    records_reset();
    last_received = system_ticks();
    last_ping = last_received;
}

static void disconnect(void)
{
    link_close();
    online = 0;
    show_offline(LINK_FAILED);
}

static LinkResult request(RequestType type, const uint8_t *data, uint8_t length)
{
    LinkResult result;

    result = link_send(type, data, length);
    if (result != LINK_OK)
        disconnect();
    return result;
}

static void request_value(RequestType type, uint8_t value)
{
    request(type, &value, 1);
}

/* Ask for another project or the list, dropping what belonged to this one. */
static void leave_chat(RequestType type, const uint8_t *data, uint8_t length)
{
    chat_reset();
    request(type, data, length);
}

/* OPTION and ESC: into the menu, or back out of it. */
static void toggle_menu(void)
{
    static const uint8_t first_page = 0;

    if (records_view() == VIEW_LIST)
        request(REQ_BACK, 0, 0);
    else
        leave_chat(REQ_LIST, &first_page, 1);
}

static void say(void)
{
    /* An empty answer approves the plan or leaves the choice to the agent. */
    if (input_length() == 0 && !chat_is_waiting())
        return;
    /* A write to a dead connection can succeed, so look before clearing. */
    if (link_check() != LINK_OK)
    {
        disconnect();
        return;
    }
    if (request(REQ_SAY, input_text(), input_length()) == LINK_OK)
    {
        input_clear();
        chat_draw_input();
    }
}

static void chat_key(uint8_t key)
{
    switch (key)
    {
    case CH_ENTER:
        say();
        return;
    case CH_ESC:
        toggle_menu();
        return;
    case CH_CURS_UP:
        if (chat_has_older())
            request_value(REQ_PAGE, chat_page_back() + 1);
        return;
    case CH_CURS_DOWN:
        if (chat_page_back() != 0)
            request_value(REQ_PAGE, chat_page_back() - 1);
        return;
    case CH_DEL:
        input_delete();
        break;
    case CH_CLR:
        input_clear();
        break;
    default:
        input_add(key);
        break;
    }
    chat_draw_input();
}

static void list_key(uint8_t key)
{
    uint8_t item;

    switch (key)
    {
    case CH_CURS_UP:
    case '-':
        list_up();
        break;
    case CH_CURS_DOWN:
    case '=':
        list_down();
        break;
    case CH_CURS_LEFT:
    case '+':
        if (list_page() != 0)
            request_value(REQ_LIST, list_page() - 1);
        break;
    case CH_CURS_RIGHT:
    case '*':
        if (list_page() + 1 < list_pages())
            request_value(REQ_LIST, list_page() + 1);
        break;
    case CH_ENTER:
        if (list_on_new())
            leave_chat(REQ_NEW, 0, 0);
        else
        {
            item = list_selected();
            leave_chat(REQ_OPEN, &item, 1);
        }
        break;
    case 'n':
    case 'N':
        leave_chat(REQ_NEW, 0, 0);
        break;
    case CH_ESC:
        toggle_menu();
        break;
    default:
        break;
    }
}

static void handle_keyboard(void)
{
    uint8_t key;

    /* Until a view arrives, leave the key for it. */
    if ((online && records_view() == VIEW_NONE) || !system_has_key())
        return;
    /* The inverse video key would otherwise set bit 7 on what is typed. */
    OS.invflg = 0;
    key = system_key();
    if (!online)
    {
        if (key == CH_ENTER)
            connect();
    }
    else if (records_view() == VIEW_CHAT)
        chat_key(key);
    else
        list_key(key);
}

/* Once a frame, which also debounces; a key acts when it goes down. */
static void handle_console(uint16_t now)
{
    uint8_t held;
    uint8_t pressed;

    if (now == console_from)
        return;
    console_from = now;
    held = ~GTIA_READ.consol & CONSOLE_ALL;
    pressed = held & ~console_last;
    console_last = held;
    if (!online || records_view() == VIEW_NONE)
        return;
    if (pressed & CONSOLE_OPTION)
        toggle_menu();
    else if (records_view() != VIEW_CHAT)
        return;
    else if ((pressed & CONSOLE_START) && chat_has_build() && !chat_is_prompt())
        request(REQ_RUN, 0, 0);
    else if ((pressed & CONSOLE_SELECT) && chat_is_working())
        request(REQ_STOP, 0, 0);
}

static void receive(uint16_t now)
{
    PollResult result;

    if (more_waiting || prced_flag || now - last_poll >= TICKS_SECOND)
    {
        last_poll = now;
        result = link_poll();
        if (result == POLL_CLOSED)
        {
            disconnect();
            return;
        }
        /* A view has been drawn over whatever the back layer held. */
        if (records_view() != VIEW_NONE)
            offline_shown = 0;
        more_waiting = result == POLL_DATA;
        if (more_waiting)
        {
            last_received = system_ticks();
            /* Keeps the colors from cycling while the user only watches. */
            OS.atract = 0;
        }
    }

    now = system_ticks();
    if (now - last_received >= TICKS_LOST)
        disconnect();
    else if (now - last_received >= TICKS_PING && now - last_ping >= TICKS_PING)
    {
        last_ping = now;
        request(REQ_PING, 0, 0);
    }
}

int main(void)
{
    uint16_t now;

    /* Makes RESET a cold start, which boots the frontend afresh. */
    OS.coldst = 1;
    /* No SIO beeps during FujiNet I/O. */
    OS.soundr = 0;
    screen_init();
    chat_draw_ready();
    stage_begin();
    /* A key already held, such as OPTION at boot, must not act. */
    console_last = ~GTIA_READ.consol & CONSOLE_ALL;
    network_init();
    prced_install();
    connect();

    for (;;)
    {
        now = system_ticks();
        handle_keyboard();
        handle_console(now);
        if (online)
            receive(now);
        /* The clock is read afresh, as a failure above may have just set retry_from. */
        else if (system_ticks() - retry_from >= TICKS_RETRY)
            connect();

        if (online && records_view() == VIEW_CHAT && chat_is_working() &&
            now - spin_from >= TICKS_SPIN)
        {
            spin_from = now;
            chat_animate();
        }
    }
}
