package main

import "runtime"

func weakPCRecommendation(cores, ramMiB int) bool {
	if cores > 0 && cores <= 2 {
		return true
	}
	return ramMiB > 0 && ramMiB <= 2048
}

func detectWeakHardware() (bool, int, int) {
	cores := runtime.NumCPU()
	ram := systemMemoryMiB()
	return weakPCRecommendation(cores, ram), cores, ram
}

func weakPCShouldOffer(s appSettings) bool {
	if s.WeakPC || s.WeakPrompted {
		return false
	}
	rec, _, _ := detectWeakHardware()
	return rec
}
