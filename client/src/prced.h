/* The SIO PROCEED interrupt, which FujiNet raises when data is waiting. */

#ifndef PRCED_H
#define PRCED_H

#include <stdint.h>

extern volatile uint8_t prced_flag;

void prced_install(void);
/* SIO turns the interrupt off, so call this after each transfer. */
void prced_enable(void);
void prced_remove(void);

#endif /* PRCED_H */
