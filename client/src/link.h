/* The TCP connection to the Fujimagine server, through the FujiNet. */

#ifndef LINK_H
#define LINK_H

#include <stdint.h>

#include "proto.h"

typedef enum
{
    LINK_OK,
    LINK_NO_HOST,
    LINK_FAILED
} LinkResult;

typedef enum
{
    POLL_IDLE,
    POLL_DATA,
    POLL_CLOSED
} PollResult;

/* Look up the server's host slot, connect and send the greeting. */
LinkResult link_open(uint8_t chat_rows, uint8_t list_rows, HelloView shows);
void link_close(void);
LinkResult link_send(RequestType type, const uint8_t *data, uint8_t length);
/* LINK_OK while the connection is still up. */
LinkResult link_check(void);
/* Read at most one chunk and apply the records it completes. */
PollResult link_poll(void);

/* "name:port/" of the last attempt, and the host slot it came from. */
const char *link_address(void);
uint8_t link_slot(void);

#endif /* LINK_H */
