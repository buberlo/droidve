#pragma once

#include <stddef.h>
#include <stdint.h>

namespace plx {

bool sysvshm_init();

long sys_shmget(int key, size_t size, int shmflg);
long sys_shmat(int shmid, const void* shmaddr, int shmflg);
long sys_shmdt(const void* shmaddr);
long sys_shmctl(int shmid, int cmd, void* buf);

}  // namespace plx
