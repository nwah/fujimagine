#include "panel.h"
#include "system.h"

/* RTCLOK's middle and low bytes, changed by the vertical blank interrupt. */
#define CLOCK_HIGH (*(volatile uint8_t *) 0x13)
#define CLOCK_LOW (*(volatile uint8_t *) 0x14)

uint16_t system_ticks(void)
{
    uint8_t high;
    uint8_t low;

    /* Read again if the low byte carried between the two reads. */
    do
    {
        high = CLOCK_HIGH;
        low = CLOCK_LOW;
    } while (high != CLOCK_HIGH);
    return (high << 8) | low;
}

void system_run_build(void)
{
    panel_remove();
    /* COLDSV, the OS cold start entry. */
    __asm__("jmp $E477");
}
