/* The two text layers and the panel's slide between them. In atari/panel.s. */

#ifndef PANEL_H
#define PANEL_H

#include <stdint.h>

/* Scan lines the panel is slid down by, which is how much of the back layer shows. */
extern uint8_t panel_offset;
/* The back layer's text; the panel's is the OS screen. */
extern uint8_t panel_back[];

void panel_init(void);
/* Returns when the panel has arrived. */
void __fastcall__ panel_slide(uint8_t offset);
/* Before the machine is restarted. */
void panel_remove(void);

#endif /* PANEL_H */
