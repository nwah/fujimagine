/* The menu: the project list and the connection, drawn on the back layer. */

#ifndef LIST_H
#define LIST_H

#include <stdint.h>

/* Rows asked of the server; one more is kept for "+ New app". */
typedef enum
{
    LIST_ITEMS = 14
} ListLimit;

void list_start(uint8_t page, uint8_t pages, uint8_t count);
void list_item(uint8_t state, const uint8_t *name, uint8_t length);
/* True when every announced item has been drawn. */
uint8_t list_is_complete(void);
/* What the agent is doing, kept across refreshes. */
void list_info(const uint8_t *text, uint8_t length);
void list_up(void);
void list_down(void);
void list_notice(const uint8_t *text, uint8_t length);

uint8_t list_page(void);
uint8_t list_pages(void);
uint8_t list_selected(void);
/* True when the selected row is "+ New app". */
uint8_t list_on_new(void);

#endif /* LIST_H */
