/* Incremental record parser: a record may arrive split over several reads. */

#ifndef PARSER_H
#define PARSER_H

#include <stdint.h>

typedef enum
{
    PARSE_TYPE,
    PARSE_LENGTH,
    PARSE_PAYLOAD
} ParsePhase;

typedef struct
{
    ParsePhase phase;
    uint8_t type;
    uint8_t length;
    uint8_t filled;
    /* Room for any length byte, so an oversized record cannot overflow. */
    uint8_t payload[255];
} Parser;

void parser_reset(Parser *parser);

/* True when this byte completes a record, held until the next call. */
uint8_t parser_feed(Parser *parser, uint8_t value);

#endif /* PARSER_H */
