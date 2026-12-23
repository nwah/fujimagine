/* Moving between the views, which differ in how far down the panel is. */

#ifndef STAGE_H
#define STAGE_H

#include <stdint.h>

typedef enum
{
    STAGE_CHAT = 0,
    STAGE_PROMPT = 48,
    STAGE_MENU = 192
} StageOffset;

/* Call once the start screen is drawn. */
void stage_begin(void);
/* Make the back layer's text invisible, before drawing something new there. */
void stage_hide(void);
/* Slide the panel to offset, then fade in hidden back text that this uncovers. */
void stage_show(uint8_t offset);
/* Draw the greeting above the prompt, hidden until stage_show. */
void stage_welcome(void);

#endif /* STAGE_H */
