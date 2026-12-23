#include <string.h>

#include <fujinet-fuji.h>
#include <fujinet-network.h>

#include "link.h"
#include "parser.h"
#include "prced.h"
#include "records.h"

typedef enum
{
    CHUNK_MAX = 255,
    HOST_NAME_MAX = 32,
    /* Length of "N1:TCP://". */
    SPEC_PREFIX = 9,
    NET_SUCCESS = 1
} LinkLimit;

/* In atari/slot.s. Volatile, as the server patches it in the disk image. */
extern volatile uint8_t slot_byte;

static HostSlot host_slots[FUJI_MAX_HOSTS];
/* FujiNet reads a whole 256 byte frame from this when opening. */
static char spec[256];
static uint8_t chunk[CHUNK_MAX];
static uint8_t frame[2 + PROTO_PAYLOAD_MAX];
static Parser parser;

uint8_t link_slot(void)
{
    return slot_byte;
}

const char *link_address(void)
{
    return spec + SPEC_PREFIX;
}

static LinkResult build_spec(void)
{
    uint8_t slot;
    uint8_t length;

    memset(spec, 0, sizeof(spec));
    strcpy(spec, "N1:TCP://");
    slot = link_slot();
    if (slot >= FUJI_MAX_HOSTS)
        return LINK_NO_HOST;
    if (!fuji_get_host_slots(host_slots, FUJI_MAX_HOSTS))
        return LINK_FAILED;
    for (length = 0; length < HOST_NAME_MAX && host_slots[slot][length] != 0; ++length)
        spec[SPEC_PREFIX + length] = host_slots[slot][length];
    if (length == 0)
        return LINK_NO_HOST;
    strcpy(spec + SPEC_PREFIX + length, ":6580/");
    return LINK_OK;
}

LinkResult link_check(void)
{
    uint16_t waiting;
    uint8_t connected;
    uint8_t error;
    FN_ERR result;

    result = network_status(spec, &waiting, &connected, &error);
    prced_enable();
    if (result != FN_ERR_OK)
        return LINK_FAILED;
    if (waiting == 0 && (connected == 0 || error > NET_SUCCESS))
        return LINK_FAILED;
    return LINK_OK;
}

LinkResult link_send(RequestType type, const uint8_t *data, uint8_t length)
{
    FN_ERR result;

    if (length > PROTO_PAYLOAD_MAX)
        length = PROTO_PAYLOAD_MAX;
    frame[0] = type;
    frame[1] = length;
    memcpy(frame + 2, data, length);
    result = network_write(spec, frame, length + 2);
    prced_enable();
    return result == FN_ERR_OK ? LINK_OK : LINK_FAILED;
}

LinkResult link_open(uint8_t chat_rows, uint8_t list_rows, HelloView shows)
{
    uint8_t hello[4];
    LinkResult result;

    result = build_spec();
    prced_enable();
    if (result != LINK_OK)
        return result;

    parser_reset(&parser);
    hello[0] = PROTO_VERSION;
    hello[1] = chat_rows;
    hello[2] = list_rows;
    hello[3] = shows;
    /* An open can succeed although the peer refused, so ask for the status. */
    if (network_open(spec, OPEN_MODE_RW, OPEN_TRANS_NONE) == FN_ERR_OK &&
        link_check() == LINK_OK && link_send(REQ_HELLO, hello, sizeof(hello)) == LINK_OK)
        return LINK_OK;
    link_close();
    return LINK_FAILED;
}

void link_close(void)
{
    network_close(spec);
    prced_enable();
}

PollResult link_poll(void)
{
    uint16_t waiting;
    uint8_t connected;
    uint8_t error;
    uint8_t wanted;
    uint8_t pos;
    int16_t got;
    FN_ERR result;

    /* Cleared first, so an interrupt during the transfer is not lost. */
    prced_flag = 0;
    result = network_status(spec, &waiting, &connected, &error);
    prced_enable();
    if (result != FN_ERR_OK)
        return POLL_CLOSED;
    if (waiting == 0)
        return connected == 0 || error > NET_SUCCESS ? POLL_CLOSED : POLL_IDLE;

    wanted = waiting < CHUNK_MAX ? waiting : CHUNK_MAX;
    got = network_read_nb(spec, chunk, wanted);
    prced_enable();
    if (got <= 0 || got > wanted)
        return POLL_CLOSED;
    for (pos = 0; pos < (uint8_t) got; ++pos)
    {
        if (parser_feed(&parser, chunk[pos]))
            record_apply(&parser);
    }
    return POLL_DATA;
}
