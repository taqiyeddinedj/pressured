// Package cgroup finds the pressure files of every cgroup and turns them
// into stall percentages.
//
// A Scanner walks the cgroup v2 tree, usually /sys/fs/cgroup, and returns
// one Sample per pressure file. The files stay open between scans, and the
// tree is walked again only every few scans. The other scans just read
// the open files again, which is much faster.
//
// A Tracker keeps the last Sample of each cgroup and resource. After two
// scans, it returns a Stall for each cgroup: how much of the time between
// the two scans was lost waiting, in percent and in time.
//
//	s := cgroup.NewScanner(os.DirFS("/sys/fs/cgroup"), 5)
//	defer s.Close()
//
//	var tr cgroup.Tracker
//	samples, _ := s.Scan(time.Now)
//	tr.Update(samples) // the first scan gives no stalls yet
//
//	time.Sleep(2 * time.Second)
//	samples, _ = s.Scan(time.Now)
//	stalls := tr.Update(samples)
package cgroup
