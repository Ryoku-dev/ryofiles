// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// How a sheet follows two fingers on a touchpad and coasts when they leave it.
// The numbers are GTK's, so it moves as it does in the other apps.

// A touchpad counts in the pointer's own pixels, which is slow for a page.
var gain = 2.5;
// how fast it slows down, in 1/s: the way still to go is speed / friction
var friction = 4;
var least = 12;
var most = 16000;
// what the last moments tell, in ms
var recent = 120;
var pause = 60;

// How far a wheel event asks to go, or 0 when it is no touchpad's. Qt rounds
// its pixels; its angle holds twelve times the same distance, unrounded.
function distance(pixels, angle) {
    if (!pixels && Math.abs(angle) >= 12) return 0;
    const fine = angle / 12;
    return -gain * (Math.abs(fine - pixels) <= 1.1 ? fine : pixels);
}

// The speed at which the fingers left, in px/s. samples: [{ at, by }], times
// in ms. Fingers that rested before they left let go of nothing.
function speed(samples, now) {
    const last = samples[samples.length - 1];
    if (!last || now - last.at > pause) return 0;
    const kept = samples.filter(sample => last.at - sample.at <= recent);
    if (kept.length < 2) return 0;
    // the first one's way was made before its time
    const way = kept.slice(1).reduce((sum, sample) => sum + sample.by, 0);
    return Math.max(-most, Math.min(most, way * 1000 / Math.max(8, last.at - kept[0].at)));
}

// A second flick in the same direction adds to the first.
function add(speed, before) {
    if (speed * before <= 0 || Math.abs(speed) < Math.abs(before) * 0.33) return speed;
    return Math.max(-most, Math.min(most, speed + before));
}

function slower(speed, seconds) { return speed * Math.exp(-friction * seconds); }
// the way it makes in that time
function way(speed, seconds) { return speed / friction * (1 - Math.exp(-friction * seconds)); }

if (typeof module !== "undefined" && module.exports) module.exports = { distance, speed, add, slower, way, gain, friction, least };
