// SPDX-License-Identifier: Apache-2.0
//go:build !amd64 || purego || race || msan || asan

package classicrfc

const abapCharSIMD = false

func putAbapASCIIPrefix(_ []byte, _ string) int { return 0 }
