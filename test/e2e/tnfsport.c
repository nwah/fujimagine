/* Loaded into a private FujiNet-PC: sends its TNFS traffic to port 26384, so a
   test can run while another TNFS server owns 16384. */
#include <netinet/in.h>
#include <sys/socket.h>

static const struct sockaddr *moved(const struct sockaddr *target, struct sockaddr_in *copy)
{
    if (!target || target->sa_family != AF_INET || ((const struct sockaddr_in *)target)->sin_port != htons(16384))
        return target;
    *copy = *(const struct sockaddr_in *)target;
    copy->sin_port = htons(26384);
    return (const struct sockaddr *)copy;
}
static int my_connect(int sock, const struct sockaddr *target, socklen_t len)
{
    struct sockaddr_in copy;
    return connect(sock, moved(target, &copy), len);
}
static ssize_t my_sendto(int sock, const void *buf, size_t size, int flags, const struct sockaddr *target, socklen_t len)
{
    struct sockaddr_in copy;
    return sendto(sock, buf, size, flags, moved(target, &copy), len);
}
__attribute__((used, section("__DATA,__interpose"))) static struct { const void *replacement, *original; } table[] = {
    { (const void *)my_connect, (const void *)connect }, { (const void *)my_sendto, (const void *)sendto } };
