<template>
  <svg viewBox="0 0 500 320" fill="none" aria-hidden="true">
    <defs>
      <linearGradient id="mint-face" x1="0" y1="0" x2=".78" y2="1">
        <stop stop-color="#ebfff2" />
        <stop offset=".43" stop-color="#73fbc4" />
        <stop offset="1" stop-color="#00a988" />
      </linearGradient>
      <linearGradient id="mint-edge">
        <stop stop-color="#bcffde" /><stop offset=".09" stop-color="#077761" />
        <stop offset=".46" stop-color="#22c99d" /><stop offset=".5" stop-color="#bbffe1" />
        <stop offset=".55" stop-color="#20a58a" /><stop offset=".95" stop-color="#074838" />
        <stop offset="1" stop-color="#75ffc9" />
      </linearGradient>
      <linearGradient id="mint-glass" x2=".9" y2=".3">
        <stop stop-color="#328a75" /><stop offset=".5" stop-color="#06352f" /><stop offset="1" stop-color="#19a88a" />
      </linearGradient>
      <radialGradient id="mint-light">
        <stop stop-color="#21ffbb" stop-opacity=".55" /><stop offset="1" stop-color="#00c99f" stop-opacity="0" />
      </radialGradient>
      <path id="mint-tile" d="M120 110Q107 103 120 96L235 38Q250 31 265 38L380 96Q393 103 380 110L265 168Q250 175 235 168Z" />
      <path id="mint-rim" d="M113.5 103V115Q113 119 120 123L235 181Q250 188 265 181L380 123Q387 119 386.5 115V103L250 168Z" />
      <g id="mint-layer" stroke="#6efbd0" stroke-width=".9">
        <use href="#mint-rim" fill="url(#mint-edge)" />
        <use href="#mint-tile" fill="url(#mint-glass)" />
        <use href="#mint-tile" transform="translate(25 10) scale(.9)" stroke-dasharray="3 5" />
      </g>
      <path id="mint-star" d="M0 -18Q2 -2 16 0Q2 2 0 18Q-2 2 -16 0Q-2 -2 0 -18" />
    </defs>
    <ellipse cx="250" cy="229" rx="214" ry="86" fill="url(#mint-light)" />
    <g stroke="#67e9bb" stroke-opacity=".33">
      <ellipse cx="250" cy="176" rx="225" ry="93" transform="rotate(-14 250 176)" stroke-dasharray="3 6" />
      <path d="M0 153h64l135 70M500 184h-76l-78 40M120 300l70-36M402 46l-86 44" />
      <circle cx="64" cy="153" r="4" fill="#78ffcc" /><circle cx="424" cy="184" r="4" fill="#78ffcc" />
    </g>
    <use href="#mint-layer" y="92" opacity=".76" />
    <use href="#mint-layer" y="47" />
    <use href="#mint-rim" fill="url(#mint-edge)" stroke="#80ffcf" />
    <use href="#mint-tile" fill="url(#mint-face)" stroke="#ddfff0" stroke-width="2" />
    <use href="#mint-tile" transform="translate(17.5 7.2) scale(.93)" stroke="#effff9" opacity=".65" />
    <g transform="translate(250 103) scale(1 .58) rotate(45)" fill="#063f36">
      <use href="#mint-star" transform="scale(3.8)" />
      <use href="#mint-star" x="39" y="-38" />
    </g>
    <use href="#mint-star" x="97" y="68" fill="#f4d085" />
    <use href="#mint-star" x="403" y="225" fill="#baffdb" />
    <use href="#mint-star" transform="translate(422 79) scale(.6)" fill="#98fdd7" />
    <circle cx="72" cy="237" r="5" fill="#efc16c" />
  </svg>
</template>
