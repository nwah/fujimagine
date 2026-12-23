/* The app the fake agent "builds". */
#include <conio.h>
#include <atari.h>

int main(void)
{
    clrscr();
    cputsxy(2, 10, "SAMPLE APP RUNNING");
    for (;;)
        OS.color4 = OS.rtclok[1];
}
