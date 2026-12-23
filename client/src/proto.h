/* Values of the Atari link protocol, version 3 (docs/protocol.md). */

#ifndef PROTO_H
#define PROTO_H

typedef enum
{
    PROTO_VERSION = 3,
    PROTO_PAYLOAD_MAX = 250
} ProtoLimit;

typedef enum
{
    REQ_HELLO = 'H',
    REQ_LIST = 'L',
    REQ_OPEN = 'O',
    REQ_NEW = 'N',
    REQ_SAY = 'S',
    REQ_STOP = 'X',
    REQ_RUN = 'R',
    REQ_PAGE = 'G',
    REQ_BACK = 'M',
    REQ_PING = 'K'
} RequestType;

typedef enum
{
    REC_PROJECTS = 'P',
    REC_PROJECT = 'p',
    REC_CHAT = 'C',
    REC_LINE = 'l',
    REC_STATUS = 's',
    REC_BUILD = 'b',
    REC_RUN = 'r',
    REC_INFO = 'i',
    REC_ERROR = 'e',
    REC_PONG = 'k'
} RecordType;

/* What the frontend shows as it says hello. */
typedef enum
{
    HELLO_CHAT = 0,
    HELLO_START = 1,
    HELLO_MENU = 2,
    HELLO_PROMPT = 3
} HelloView;

typedef enum
{
    WHO_YOU = 0,
    WHO_AGENT = 1,
    WHO_SYSTEM = 2,
    WHO_BLANK = 3
} Speaker;

typedef enum
{
    STATE_IDLE = 0,
    STATE_WORKING = 1,
    STATE_QUESTION = 2,
    STATE_READY = 3,
    STATE_FAILED = 4,
    /* The agent waits for the user to approve its plan. */
    STATE_PLAN = 5
} ProjectState;

#endif /* PROTO_H */
