#include "chat.h"
#include "launch.h"
#include "link.h"
#include "list.h"
#include "panel.h"
#include "prced.h"
#include "proto.h"
#include "records.h"
#include "stage.h"
#include "system.h"

static View view;

void records_reset(void)
{
    view = VIEW_NONE;
    chat_reset();
}

View records_view(void)
{
    return view;
}

static void apply_status(const uint8_t *data, uint8_t length)
{
    chat_set_status(data[0], data + 1, length - 1);
    if (view == VIEW_CHAT)
    {
        chat_draw_status();
        chat_draw_input();
        chat_draw_help();
    }
}

/* A chat is complete, so bring it into view. */
static void arrive_chat(void)
{
    if (!chat_is_prompt())
        stage_show(STAGE_CHAT);
    else if (panel_offset != STAGE_PROMPT)
    {
        stage_welcome();
        stage_show(STAGE_PROMPT);
    }
}

/* The menu comes into view only once it is whole. */
static void arrive_list(void)
{
    if (list_is_complete())
        stage_show(STAGE_MENU);
}

static void apply_error(const uint8_t *data, uint8_t length)
{
    if (view == VIEW_LIST)
        list_notice(data, length);
    else
        chat_notice(data, length);
}

/* Records too short for their fixed fields are dropped. */
void record_apply(const Parser *record)
{
    const uint8_t *data;
    uint8_t length;

    data = record->payload;
    length = record->length;
    switch (record->type)
    {
    case REC_PROJECTS:
        if (length >= 3)
        {
            view = VIEW_LIST;
            /* A menu already in view is only being refreshed. */
            if (panel_offset != STAGE_MENU)
                stage_hide();
            list_start(data[0], data[1], data[2]);
            arrive_list();
        }
        break;
    case REC_PROJECT:
        if (length >= 1 && view == VIEW_LIST)
        {
            list_item(data[0], data + 1, length - 1);
            arrive_list();
        }
        break;
    case REC_INFO:
        if (view == VIEW_LIST)
            list_info(data, length);
        break;
    case REC_CHAT:
        if (length >= 2)
        {
            view = VIEW_CHAT;
            chat_show(data[0], data[1], data + 2, length - 2);
        }
        break;
    case REC_LINE:
        if (length >= 1 && view == VIEW_CHAT)
            chat_line(data[0], data + 1, length - 1);
        break;
    case REC_STATUS:
        if (length >= 1)
            apply_status(data, length);
        break;
    case REC_BUILD:
        if (length >= 2)
        {
            chat_set_build(data[0] | (data[1] << 8));
            /* The last record of a chat, though it also comes on its own. */
            if (view == VIEW_CHAT)
            {
                chat_draw_help();
                arrive_chat();
            }
        }
        break;
    case REC_RUN:
        /* Closed before the wait, so that nothing is received during it. */
        link_close();
        prced_remove();
        /* With no payload there is no name and no HELP key. */
        if (length != 0)
            launch_show(data[0], data + 1, length - 1);
        else
            launch_show(0, data, 0);
        system_run_build();
        break;
    case REC_ERROR:
        apply_error(data, length);
        break;
    default:
        break;
    }
}
