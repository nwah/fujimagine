/*
 * Player/missile graphics: one sprite moved by joystick 0, one bouncing by
 * itself, a collision test, a sound effect and a vertical blank routine.
 *
 * Build: cl65 -t atari -O -o sprites.xex sprites.c sprites_irq.s
 */
#include <atari.h>
#include <conio.h>
#include <stdlib.h>
#include <string.h>

#define PM_SIZE      2048   /* single-line resolution; must start on a 2K boundary */
#define PLAYER0_AT   1024   /* offsets the hardware fixes inside that 2K */
#define PLAYER1_AT   1280
#define SHAPE_ROWS   8
#define LEFT_EDGE    48     /* visible area in player coordinates */
#define RIGHT_EDGE   200
#define TOP_EDGE     32
#define BOTTOM_EDGE  216
#define SOUND_FRAMES 12

/* shared with the vertical blank routine, so global and not static */
unsigned char player_x = 80;
unsigned char bounce_x = 160;
void vbi_install(void);

/*
 * cc65 cannot align a variable to 2K, and a fixed address could collide with the
 * program, heap or stack. So reserve twice the room and align at run time.
 */
static unsigned char pm_room[PM_SIZE * 2 - 1];

static const unsigned char shape[SHAPE_ROWS] = {
    0x18, 0x3C, 0x7E, 0xDB, 0xFF, 0x5A, 0x81, 0x42
};

int main(void)
{
    static unsigned char *pm_base, *player0, *player1;
    static unsigned char player_y = 120, bounce_y = 60;
    static signed char bounce_dx = -1, bounce_dy = 1;
    static unsigned char frame, stick, touching, was_touching, sound_left;
    static unsigned int hits;
    static char digits[6];

    pm_base = (unsigned char *)(((unsigned)pm_room + PM_SIZE - 1) & ~(PM_SIZE - 1));
    player0 = pm_base + PLAYER0_AT;
    player1 = pm_base + PLAYER1_AT;

    clrscr();
    cursor(0);
    cputs("Joystick 0 moves. Touch the other one.\r\nHits: 0");

    ANTIC.pmbase = (unsigned)pm_base >> 8;
    OS.pcolr0 = 0x36;               /* colours have OS shadows: use them */
    OS.pcolr1 = 0xC8;
    OS.gprior = 1;                  /* players in front of the playfield */
    vbi_install();
    OS.sdmctl = 0x3A;               /* normal playfield, player DMA, single line */
    GTIA_WRITE.gractl = 2;          /* feed that DMA to the players; no shadow */
    GTIA_WRITE.hitclr = 1;
    POKEY_WRITE.audctl = 0;
    POKEY_WRITE.skctl = 3;          /* POKEY out of reset, whatever SIO left */

    for (;;)    /* never return from main: that leaves to DOS */
    {
        /* RTCLOK ticks in the vertical blank: once per frame, no tearing */
        frame = OS.rtclok[2];
        while (OS.rtclok[2] == frame)
        {
        }
        OS.atract = 0;              /* a joystick does not stop attract mode */

        /* collisions latch while the frame is drawn: read, then clear */
        touching = GTIA_READ.p0pl & 0x02;
        GTIA_WRITE.hitclr = 1;

        /* vertical movement is moving bytes; rows left behind must be erased */
        memset(player0 + player_y, 0, SHAPE_ROWS);
        memset(player1 + bounce_y, 0, SHAPE_ROWS);

        stick = OS.stick0;          /* a bit is 0 while that way is pushed */
        if (!(stick & JOY_LEFT_MASK) && player_x > LEFT_EDGE)
            --player_x;
        if (!(stick & JOY_RIGHT_MASK) && player_x < RIGHT_EDGE)
            ++player_x;
        if (!(stick & JOY_UP_MASK) && player_y > TOP_EDGE)
            --player_y;
        if (!(stick & JOY_DOWN_MASK) && player_y < BOTTOM_EDGE)
            ++player_y;

        if (bounce_x <= LEFT_EDGE || bounce_x >= RIGHT_EDGE)
            bounce_dx = -bounce_dx;
        if (bounce_y <= TOP_EDGE || bounce_y >= BOTTOM_EDGE)
            bounce_dy = -bounce_dy;
        bounce_x += bounce_dx;
        bounce_y += bounce_dy;

        memcpy(player0 + player_y, shape, SHAPE_ROWS);
        memcpy(player1 + bounce_y, shape, SHAPE_ROWS);

        if (touching && !was_touching)
        {
            sound_left = SOUND_FRAMES;
            utoa(++hits, digits, 10);
            cputsxy(6, 1, digits);
        }
        was_touching = touching;

        /* fading pure tone; the last step writes volume 0, which silences it */
        if (sound_left)
        {
            --sound_left;
            POKEY_WRITE.audf1 = 60;
            POKEY_WRITE.audc1 = 0xA0 | sound_left;
        }
    }
}
