#include "parser.h"

void parser_reset(Parser *parser)
{
    parser->phase = PARSE_TYPE;
}

uint8_t parser_feed(Parser *parser, uint8_t value)
{
    switch (parser->phase)
    {
    case PARSE_TYPE:
        parser->type = value;
        parser->phase = PARSE_LENGTH;
        return 0;
    case PARSE_LENGTH:
        parser->length = value;
        parser->filled = 0;
        if (value != 0)
        {
            parser->phase = PARSE_PAYLOAD;
            return 0;
        }
        break;
    default:
        parser->payload[parser->filled] = value;
        ++parser->filled;
        if (parser->filled < parser->length)
            return 0;
        break;
    }
    parser->phase = PARSE_TYPE;
    return 1;
}
