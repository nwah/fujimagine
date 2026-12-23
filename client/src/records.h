/* Applies the server's records to the views. */

#ifndef RECORDS_H
#define RECORDS_H

#include "parser.h"

typedef enum
{
    VIEW_NONE,
    VIEW_LIST,
    VIEW_CHAT
} View;

/* No view until the server sends one. */
void records_reset(void);
View records_view(void);
void record_apply(const Parser *record);

#endif /* RECORDS_H */
