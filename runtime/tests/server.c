#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <poll.h>
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/shm.h>
#include <sys/un.h>
#include <sys/utsname.h>
#include <sys/wait.h>
#include <unistd.h>

#define CHECK(expr) do { if (!(expr)) { perror(#expr); exit(1); } } while (0)
static volatile sig_atomic_t stopping;
static void terminate(int sig) { (void)sig; stopping = 1; }

static int listen_tcp(int port) {
    int fd = socket(AF_INET, SOCK_STREAM, 0), one = 1;
    CHECK(fd >= 0);
    CHECK(setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &one, sizeof(one)) == 0);
    struct sockaddr_in addr = {.sin_family = AF_INET, .sin_port = htons(port),
                               .sin_addr.s_addr = htonl(INADDR_LOOPBACK)};
    CHECK(bind(fd, (struct sockaddr *)&addr, sizeof(addr)) == 0);
    CHECK(listen(fd, 8) == 0);
    return fd;
}

static int check_abstract_socket(void) {
    // Both instances must own the same guest name simultaneously.
    struct sockaddr_un addr = {.sun_family = AF_UNIX, .sun_path = "\0server\0test"};
    socklen_t len = offsetof(struct sockaddr_un, sun_path) + sizeof("\0server\0test") - 1;
    int fd = socket(AF_UNIX, SOCK_STREAM, 0);
    int client = socket(AF_UNIX, SOCK_STREAM, 0);
    CHECK(fd >= 0 && client >= 0);
    CHECK(bind(fd, (struct sockaddr *)&addr, len) == 0);
    CHECK(listen(fd, 1) == 0);
    CHECK(connect(client, (struct sockaddr *)&addr, len) == 0);
    close(client);
    return fd;
}

int main(int argc, char **argv) {
    CHECK(argc == 3);
    const char *id = getenv("DROIDVE_INSTANCE_ID");
    struct utsname host;
    char cwd[128];
    CHECK(id && uname(&host) == 0 && getcwd(cwd, sizeof(cwd)));
    int marker = open("/tmp/owner", O_WRONLY | O_CREAT | O_TRUNC, 0600);
    CHECK(marker >= 0 && write(marker, id, strlen(id)) == (ssize_t)strlen(id));
    close(marker);
    int segment = shmget(1234, 128, IPC_CREAT | IPC_EXCL | 0600);
    CHECK(segment >= 0);
    char *shared = shmat(segment, NULL, 0);
    CHECK(shared != (void *)-1);
    strcpy(shared, id);
    struct sigaction action = {.sa_handler = terminate};
    CHECK(sigaction(SIGTERM, &action, NULL) == 0);
    sigset_t mask, current;
    sigemptyset(&mask);
    sigaddset(&mask, SIGTERM);
    CHECK(sigprocmask(SIG_BLOCK, &mask, NULL) == 0);
    CHECK(sigprocmask(SIG_SETMASK, NULL, &current) == 0 && sigismember(&current, SIGTERM));
    CHECK(sigprocmask(SIG_UNBLOCK, &mask, NULL) == 0);
    int pipes = !strcmp(argv[2], "--pipes");
    int listener = pipes ? -1 : listen_tcp(atoi(argv[1]));
    int local = pipes ? -1 : check_abstract_socket();
    pid_t child = fork();
    CHECK(child >= 0);
    if (!child) {
        while (!stopping) usleep(10000);
        _exit(strcmp(shared, id) != 0);
    }
    struct pollfd input = {.fd = pipes ? STDIN_FILENO : listener, .events = POLLIN};
    while (!stopping) {
        int ready = poll(&input, 1, 200);
        if (!ready || (ready < 0 && errno == EINTR)) continue;
        CHECK(ready > 0);
        int fd = pipes ? STDIN_FILENO : accept(listener, NULL, NULL);
        if (fd < 0 && errno == EINTR) continue;
        CHECK(fd >= 0);
        char request;
        ssize_t n = read(fd, &request, 1);
        if (n < 0 && errno == EINTR) continue;
        CHECK(n == 1 && request == '?');
        CHECK(dprintf(pipes ? STDOUT_FILENO : fd, "%s %s %s %d\n",
                      shared, host.nodename, cwd, getpid()) > 0);
        if (!pipes) close(fd);
    }
    if (!pipes) { close(listener); close(local); }
    int status;
    CHECK(waitpid(child, &status, 0) == child && WIFEXITED(status) && WEXITSTATUS(status) == 0);
    CHECK(shmdt(shared) == 0 && shmctl(segment, IPC_RMID, NULL) == 0);
    return 0;
}
