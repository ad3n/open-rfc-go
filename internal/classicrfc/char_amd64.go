// SPDX-License-Identifier: Apache-2.0
//go:build !purego && !race && !msan && !asan

package classicrfc

const abapCharSIMD = true

// putAbapASCIIPrefix accepts a validated CHAR value and its destination.
// It pads the field if all of text is ASCII. Otherwise it stops at a UTF-8
// character boundary so the Go encoder can continue at the returned offset.
//
//go:noescape
func putAbapASCIIPrefix(dst []byte, text string) (processed int)
