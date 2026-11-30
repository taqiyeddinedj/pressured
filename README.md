# pressured

`stalltop` shows which cgroups are stalled on CPU, memory and IO, using Linux
pressure stall information (PSI). Like `top`, but for waiting instead of usage:
it tells you which service, container or Kubernetes pod is losing time.

## Requirements

Linux with cgroup v2 and PSI enabled (kernel 4.20 or newer). Check with:

    cat /sys/fs/cgroup/cpu.pressure

## Install

    go install github.com/taqiyeddinedj/pressured/cmd/stalltop@latest

## Usage

    stalltop                    refresh every 2 seconds, Ctrl+C to quit
    stalltop -once              measure one interval, print, and exit
    stalltop -top 5             show at most 5 cgroups per resource
    stalltop -interval 5s       refresh every 5 seconds
    stalltop -h                 all flags

## Example

```
❯ ./stalltop -once -top 3
CPU
SOME     FULL     CGROUP
  0.37%    0.00%  .
  0.32%    0.30%  system.slice
  0.13%    0.13%  system.slice/docker-a16429b0e77b.scope

MEMORY
SOME     FULL     CGROUP
  0.02%    0.02%  system.slice/docker-a16429b0e77b.scope/kubelet.slice/kubelet-kubepods.slice/kubelet-kubepods-burstable.slice/kubelet-kubepods-burstable-pod30dda1e9.slice
  0.02%    0.02%  user.slice/user-1000.slice/user@1000.service/app.slice
  0.02%    0.02%  user.slice/user-1000.slice/user@1000.service

IO
SOME     FULL     CGROUP
  0.06%    0.06%  system.slice/docker-a16429b0e77b.scope/kubelet.slice/kubelet-kubepods.slice/kubelet-kubepods-burstable.slice/kubelet-kubepods-burstable-pod30dda1e9.slice
  0.04%    0.04%  .
  0.03%    0.03%  user.slice/user-1000.slice/user@1000.service/app.slice
```

## Reading the output

SOME is the share of the interval during which at least one task in the
cgroup was waiting for the resource. FULL is the share during which all of
its tasks were waiting at once, so the cgroup made no progress. Both are
computed from the kernel's total counters over the exact time between two
readings.

## License

MIT