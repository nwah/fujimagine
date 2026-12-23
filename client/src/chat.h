/* The chat view, drawn on the panel. The transcript lives only in screen memory.
   A chat without a name is the prompt for a new app, which looks like BASIC. */

#ifndef CHAT_H
#define CHAT_H

#include <stdint.h>

typedef enum
{
    CHAT_ROWS = 18
} ChatLimit;

/* Forget the status, build and paging of the chat that was open. */
void chat_reset(void);
/* Draw the prompt with nothing in it but what has been typed. */
void chat_draw_ready(void);
/* Clear the panel and draw an empty chat, or the prompt if there is no name. */
void chat_show(uint8_t back, uint8_t more, const uint8_t *name, uint8_t length);
void chat_line(uint8_t who, const uint8_t *text, uint8_t length);
void chat_set_status(uint8_t state, const uint8_t *text, uint8_t length);
void chat_set_build(uint16_t number);

void chat_draw_status(void);
void chat_draw_input(void);
void chat_draw_help(void);
/* A message on the status row that leaves the stored status alone. */
void chat_notice(const uint8_t *text, uint8_t length);
/* Step the activity glyph while the agent works. */
void chat_animate(void);

uint8_t chat_is_prompt(void);
uint8_t chat_page_back(void);
uint8_t chat_has_older(void);
uint8_t chat_has_build(void);
uint8_t chat_is_working(void);
/* True when the agent waits for an answer or for approval. */
uint8_t chat_is_waiting(void);

#endif /* CHAT_H */
