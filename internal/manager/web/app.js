/* HassFleet dashboard. Plain JavaScript, no build step. */
"use strict";

const REPO_URL = "https://github.com/BlameTheDNS/HassFleet";
const ADD_REPO_LINK = "https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=" + encodeURIComponent(REPO_URL);

// Material Design Icons (the set Home Assistant uses).
const P = {
  battery: "M16,20H8V6H16M16.67,4H15V2H9V4H7.33A1.33,1.33 0 0,0 6,5.33V20.67C6,21.4 6.6,22 7.33,22H16.67A1.33,1.33 0 0,0 18,20.67V5.33C18,4.6 17.4,4 16.67,4M15,16H9V19H15V16Z",
  restart: "M12,4C14.1,4 16.1,4.8 17.6,6.3C20.7,9.4 20.7,14.5 17.6,17.6C15.8,19.5 13.3,20.2 10.9,19.9L11.4,17.9C13.1,18.1 14.9,17.5 16.2,16.2C18.5,13.9 18.5,10.1 16.2,7.7C15.1,6.6 13.5,6 12,6V10.6L7,5.6L12,0.6V4M6.3,17.6C3.7,15 3.3,11 5.1,7.9L6.6,9.4C5.5,11.6 5.9,14.4 7.8,16.2C8.3,16.7 8.9,17.1 9.6,17.4L9,19.4C8,19 7.1,18.4 6.3,17.6Z",
  autorenew: "M12,6V9L16,5L12,1V4A8,8 0 0,0 4,12C4,13.57 4.46,15.03 5.24,16.26L6.7,14.8C6.25,13.97 6,13 6,12A6,6 0 0,1 12,6M18.76,7.74L17.3,9.2C17.74,10.04 18,11 18,12A6,6 0 0,1 12,18V15L8,19L12,23V20A8,8 0 0,0 20,12C20,10.43 19.54,8.97 18.76,7.74Z",
  lifebuoy: "M19.79,15.41C20.74,13.24 20.74,10.75 19.79,8.59L17.05,9.83C17.65,11.21 17.65,12.78 17.06,14.17L19.79,15.41M15.42,4.21C13.25,3.26 10.76,3.26 8.59,4.21L9.83,6.94C11.22,6.35 12.79,6.35 14.18,6.95L15.42,4.21M4.21,8.58C3.26,10.76 3.26,13.24 4.21,15.42L6.95,14.17C6.35,12.79 6.35,11.21 6.95,9.82L4.21,8.58M8.59,19.79C10.76,20.74 13.25,20.74 15.42,19.78L14.18,17.05C12.8,17.65 11.22,17.65 9.84,17.06L8.59,19.79M12,2A10,10 0 0,1 22,12A10,10 0 0,1 12,22A10,10 0 0,1 2,12A10,10 0 0,1 12,2M12,8A4,4 0 0,0 8,12A4,4 0 0,0 12,16A4,4 0 0,0 16,12A4,4 0 0,0 12,8Z",
  menu: "M3,6H21V8H3V6M3,11H21V13H3V11M3,16H21V18H3V16Z",
  fleet: "M13,19H14A1,1 0 0,1 15,20H22V22H15A1,1 0 0,1 14,23H10A1,1 0 0,1 9,22H2V20H9A1,1 0 0,1 10,19H11V17H4A1,1 0 0,1 3,16V12A1,1 0 0,1 4,11H20A1,1 0 0,1 21,12V16A1,1 0 0,1 20,17H13V19M4,3H20A1,1 0 0,1 21,4V8A1,1 0 0,1 20,9H4A1,1 0 0,1 3,8V4A1,1 0 0,1 4,3M9,7H10V5H9V7M9,15H10V13H9V15M5,5V7H7V5H5M5,13V15H7V13H5Z",
  update: "M21,10.12H14.22L16.96,7.3C14.23,4.6 9.81,4.5 7.08,7.2C4.35,9.91 4.35,14.28 7.08,17C9.81,19.7 14.23,19.7 16.96,17C18.32,15.65 19,14.08 19,12.1H21C21,14.08 20.12,16.65 18.36,18.39C14.85,21.87 9.15,21.87 5.64,18.39C2.14,14.92 2.11,9.28 5.62,5.81C9.13,2.34 14.76,2.34 18.27,5.81L21,3V10.12M12.5,8V12.25L16,14.33L15.28,15.54L11,13V8H12.5Z",
  wrench: "M22.7,19L13.6,9.9C14.5,7.6 14,4.9 12.1,3C10.1,1 7.1,0.6 4.7,1.7L9,6L6,9L1.6,4.7C0.4,7.1 0.9,10.1 2.9,12.1C4.8,14 7.5,14.5 9.8,13.6L18.9,22.7C19.3,23.1 19.9,23.1 20.3,22.7L22.6,20.4C23.1,20 23.1,19.3 22.7,19Z",
  history: "M13.5,8H12V13L16.28,15.54L17,14.33L13.5,12.25V8M13,3A9,9 0 0,0 4,12H1L4.96,16.03L9,12H6A7,7 0 0,1 13,5A7,7 0 0,1 20,12A7,7 0 0,1 13,19C11.07,19 9.32,18.21 8.06,16.94L6.64,18.36C8.27,20 10.5,21 13,21A9,9 0 0,0 22,12A9,9 0 0,0 13,3",
  cog: "M12,15.5A3.5,3.5 0 0,1 8.5,12A3.5,3.5 0 0,1 12,8.5A3.5,3.5 0 0,1 15.5,12A3.5,3.5 0 0,1 12,15.5M19.43,12.97C19.47,12.65 19.5,12.33 19.5,12C19.5,11.67 19.47,11.34 19.43,11L21.54,9.37C21.73,9.22 21.78,8.95 21.66,8.73L19.66,5.27C19.54,5.05 19.27,4.96 19.05,5.05L16.56,6.05C16.04,5.66 15.5,5.32 14.87,5.07L14.5,2.42C14.46,2.18 14.25,2 14,2H10C9.75,2 9.54,2.18 9.5,2.42L9.13,5.07C8.5,5.32 7.96,5.66 7.44,6.05L4.95,5.05C4.73,4.96 4.46,5.05 4.34,5.27L2.34,8.73C2.21,8.95 2.27,9.22 2.46,9.37L4.57,11C4.53,11.34 4.5,11.67 4.5,12C4.5,12.33 4.53,12.65 4.57,12.97L2.46,14.63C2.27,14.78 2.21,15.05 2.34,15.27L4.34,18.73C4.46,18.95 4.73,19.03 4.95,18.95L7.44,17.94C7.96,18.34 8.5,18.68 9.13,18.93L9.5,21.58C9.54,21.82 9.75,22 10,22H14C14.25,22 14.46,21.82 14.5,21.58L14.87,18.93C15.5,18.67 16.04,18.34 16.56,17.94L19.05,18.95C19.27,19.03 19.54,18.95 19.66,18.73L21.66,15.27C21.78,15.05 21.73,14.78 21.54,14.63L19.43,12.97Z",
  refresh: "M17.65,6.35C16.2,4.9 14.21,4 12,4A8,8 0 0,0 4,12A8,8 0 0,0 12,20C15.73,20 18.84,17.45 19.73,14H17.65C16.83,16.33 14.61,18 12,18A6,6 0 0,1 6,12A6,6 0 0,1 12,6C13.66,6 15.14,6.69 16.22,7.78L13,11H20V4L17.65,6.35Z",
  dots: "M12,16A2,2 0 0,1 14,18A2,2 0 0,1 12,20A2,2 0 0,1 10,18A2,2 0 0,1 12,16M12,10A2,2 0 0,1 14,12A2,2 0 0,1 12,14A2,2 0 0,1 10,12A2,2 0 0,1 12,10M12,4A2,2 0 0,1 14,6A2,2 0 0,1 12,8A2,2 0 0,1 10,6A2,2 0 0,1 12,4Z",
  magnify: "M9.5,3A6.5,6.5 0 0,1 16,9.5C16,11.11 15.41,12.59 14.44,13.73L14.71,14H15.5L20.5,19L19,20.5L14,15.5V14.71L13.73,14.44C12.59,15.41 11.11,16 9.5,16A6.5,6.5 0 0,1 3,9.5A6.5,6.5 0 0,1 9.5,3M9.5,5C7,5 5,7 5,9.5C5,12 7,14 9.5,14C12,14 14,12 14,9.5C14,7 12,5 9.5,5Z",
  plus: "M19,13H13V19H11V13H5V11H11V5H13V11H19V13Z",
  ok: "M12 2C6.5 2 2 6.5 2 12S6.5 22 12 22 22 17.5 22 12 17.5 2 12 2M10 17L5 12L6.41 10.59L10 14.17L17.59 6.58L19 8L10 17Z",
  alert: "M13,13H11V7H13M13,17H11V15H13M12,2A10,10 0 0,0 2,12A10,10 0 0,0 12,22A10,10 0 0,0 22,12A10,10 0 0,0 12,2Z",
  offline: "M19.8 22.6L17.15 20H6.5Q4.2 20 2.6 18.4T1 14.5Q1 12.58 2.19 11.08 3.38 9.57 5.25 9.15 5.33 8.95 5.4 8.76 5.5 8.57 5.55 8.35L1.4 4.2L2.8 2.8L21.2 21.2M6.5 18H15.15L7.1 9.95Q7.05 10.23 7.03 10.5 7 10.73 7 11H6.5Q5.05 11 4.03 12.03 3 13.05 3 14.5 3 15.95 4.03 17 5.05 18 6.5 18M21.6 18.75L20.15 17.35Q20.58 17 20.79 16.54 21 16.08 21 15.5 21 14.45 20.27 13.73 19.55 13 18.5 13H17V11Q17 8.93 15.54 7.46 14.08 6 12 6 11.33 6 10.7 6.16 10.07 6.33 9.5 6.68L8.05 5.23Q8.93 4.63 9.91 4.31 10.9 4 12 4 14.93 4 16.96 6.04 19 8.07 19 11 20.73 11.2 21.86 12.5 23 13.78 23 15.5 23 16.5 22.63 17.31 22.25 18.15 21.6 18.75Z",
  chip: "M6,4H18V5H21V7H18V9H21V11H18V13H21V15H18V17H21V19H18V20H6V19H3V17H6V15H3V13H6V11H3V9H6V7H3V5H6V4M11,15V18H12V15H11M13,15V18H14V15H13M15,15V18H16V15H15Z",
  pkg: "M21,16.5C21,16.88 20.79,17.21 20.47,17.38L12.57,21.82C12.41,21.94 12.21,22 12,22C11.79,22 11.59,21.94 11.43,21.82L3.53,17.38C3.21,17.21 3,16.88 3,16.5V7.5C3,7.12 3.21,6.79 3.53,6.62L11.43,2.18C11.59,2.06 11.79,2 12,2C12.21,2 12.41,2.06 12.57,2.18L20.47,6.62C20.79,6.79 21,7.12 21,7.5V16.5M12,4.15L10.11,5.22L16,8.61L17.96,7.5L12,4.15M6.04,7.5L12,10.85L13.96,9.75L8.08,6.35L6.04,7.5M5,15.91L11,19.29V12.58L5,9.21V15.91M19,15.91V9.21L13,12.58V19.29L19,15.91Z",
  puzzle: "M20.5,11H19V7C19,5.89 18.1,5 17,5H13V3.5A2.5,2.5 0 0,0 10.5,1A2.5,2.5 0 0,0 8,3.5V5H4A2,2 0 0,0 2,7V10.8H3.5C5,10.8 6.2,12 6.2,13.5C6.2,15 5,16.2 3.5,16.2H2V20A2,2 0 0,0 4,22H7.8V20.5C7.8,19 9,17.8 10.5,17.8C12,17.8 13.2,19 13.2,20.5V22H17A2,2 0 0,0 19,20V16H20.5A2.5,2.5 0 0,0 23,13.5A2.5,2.5 0 0,0 20.5,11Z",
  lan: "M4,1C2.89,1 2,1.89 2,3V7C2,8.11 2.89,9 4,9H1V11H13V9H10C11.11,9 12,8.11 12,7V3C12,1.89 11.11,1 10,1H4M4,3H10V7H4V3M3,13V18L3,20H10V18H5V13H3M14,13C12.89,13 12,13.89 12,15V19C12,20.11 12.89,21 14,21H11V23H23V21H20C21.11,21 22,20.11 22,19V15C22,13.89 21.11,13 20,13H14M14,15H20V19H14V15Z",
  close: "M19,6.41L17.59,5L12,10.59L6.41,5L5,6.41L10.59,12L5,17.59L6.41,19L12,13.41L17.59,19L19,17.59L13.41,12L19,6.41Z",
  copy: "M19,21H8V7H19M19,5H8A2,2 0 0,0 6,7V21A2,2 0 0,0 8,23H19A2,2 0 0,0 21,21V7A2,2 0 0,0 19,5M16,1H4A2,2 0 0,0 2,3V17H4V3H16V1Z",
  open: "M14,3V5H17.59L7.76,14.83L9.17,16.24L19,6.41V10H21V3M19,19H5V5H12V3H5C3.89,3 3,3.9 3,5V19A2,2 0 0,0 5,21H19A2,2 0 0,0 21,19V12H19V19Z",
  backup: "M12,3A9,9 0 0,0 3,12H0L4,16L8,12H5A7,7 0 0,1 12,5A7,7 0 0,1 19,12A7,7 0 0,1 12,19C10.5,19 9.09,18.5 7.94,17.7L6.5,19.14C8.04,20.3 9.94,21 12,21A9,9 0 0,0 21,12A9,9 0 0,0 12,3M14,12A2,2 0 0,0 12,10A2,2 0 0,0 10,12A2,2 0 0,0 12,14A2,2 0 0,0 14,12Z",
  account: "M16,17V19H2V17S2,13 9,13 16,17 16,17M12.5,7.5A3.5,3.5 0 1,0 9,11A3.5,3.5 0 0,0 12.5,7.5M15.94,13A5.32,5.32 0 0,1 18,17V19H22V17S22,13.37 15.94,13M15,4A3.39,3.39 0 0,0 13.07,4.59A5,5 0 0,1 13.07,10.41A3.39,3.39 0 0,0 15,11A3.5,3.5 0 0,0 15,4Z",
  chevron: "M8.59,16.58L13.17,12L8.59,7.41L10,6L16,12L10,18L8.59,16.58Z",
  palette: "M17.5,12A1.5,1.5 0 0,1 16,10.5A1.5,1.5 0 0,1 17.5,9A1.5,1.5 0 0,1 19,10.5A1.5,1.5 0 0,1 17.5,12M14.5,8A1.5,1.5 0 0,1 13,6.5A1.5,1.5 0 0,1 14.5,5A1.5,1.5 0 0,1 16,6.5A1.5,1.5 0 0,1 14.5,8M9.5,8A1.5,1.5 0 0,1 8,6.5A1.5,1.5 0 0,1 9.5,5A1.5,1.5 0 0,1 11,6.5A1.5,1.5 0 0,1 9.5,8M6.5,12A1.5,1.5 0 0,1 5,10.5A1.5,1.5 0 0,1 6.5,9A1.5,1.5 0 0,1 8,10.5A1.5,1.5 0 0,1 6.5,12M12,3A9,9 0 0,0 3,12A9,9 0 0,0 12,21A1.5,1.5 0 0,0 13.5,19.5C13.5,19.11 13.35,18.76 13.11,18.5C12.88,18.23 12.73,17.88 12.73,17.5A1.5,1.5 0 0,1 14.23,16H16A5,5 0 0,0 21,11C21,6.58 16.97,3 12,3Z",
  star: "M12,17.27L18.18,21L16.54,14.64L21.5,10.25L14.91,9.68L12,3.5L9.09,9.68L2.5,10.25L7.45,14.64L5.82,21L12,17.27Z",
  person: "M12,4A4,4 0 0,1 16,8A4,4 0 0,1 12,12A4,4 0 0,1 8,8A4,4 0 0,1 12,4M12,14C16.42,14 20,15.79 20,18V20H4V18C4,15.79 7.58,14 12,14Z",
  folder: "M10,4H4C2.89,4 2,4.89 2,6V18A2,2 0 0,0 4,20H20A2,2 0 0,0 22,18V8C22,6.89 21.1,6 20,6H12L10,4Z",
  link: "M3.9,12C3.9,10.29 5.29,8.9 7,8.9H11V7H7A5,5 0 0,0 2,12A5,5 0 0,0 7,17H11V15.1H7C5.29,15.1 3.9,13.71 3.9,12M8,13H16V11H8V13M17,7H13V8.9H17C18.71,8.9 20.1,10.29 20.1,12C20.1,13.71 18.71,15.1 17,15.1H13V17H17A5,5 0 0,0 22,12A5,5 0 0,0 17,7Z",
  key: "M7,14A2,2 0 0,1 5,12A2,2 0 0,1 7,10A2,2 0 0,1 9,12A2,2 0 0,1 7,14M12.65,10C11.83,7.67 9.61,6 7,6A6,6 0 0,0 1,12A6,6 0 0,0 7,18C9.61,18 11.83,16.33 12.65,14H17V18H21V14H23V10H12.65Z",
  bell: "M21,19V20H3V19L5,17V11C5,7.9 7.03,5.17 10,4.29C10,4.19 10,4.1 10,4A2,2 0 0,1 12,2A2,2 0 0,1 14,4C14,4.1 14,4.19 14,4.29C16.97,5.17 19,7.9 19,11V17L21,19M14,21A2,2 0 0,1 12,23A2,2 0 0,1 10,21",
  shield: "M12,1L3,5V11C3,16.55 6.84,21.74 12,23C17.16,21.74 21,16.55 21,11V5L12,1M10,17L6,13L7.41,11.59L10,14.17L16.59,7.58L18,9L10,17Z",
  download: "M5,20H19V18H5M19,9H15V3H9V9H5L12,16L19,9Z",
  check: "M21,7L9,19L3.5,13.5L4.91,12.09L9,16.17L19.59,5.59L21,7Z",
  back: "M20,11V13H8L13.5,18.5L12.08,19.92L4.16,12L12.08,4.08L13.5,5.5L8,11H20Z",
  pencil: "M20.71,7.04C21.1,6.65 21.1,6 20.71,5.63L18.37,3.29C18,2.9 17.35,2.9 16.96,3.29L15.12,5.12L18.87,8.87M3,17.25V21H6.75L17.81,9.93L14.06,6.18L3,17.25Z",
  info: "M11,9H13V7H11M12,20C7.59,20 4,16.41 4,12C4,7.59 7.59,4 12,4C16.41,4 20,7.59 20,12C20,16.41 16.41,20 12,20M12,2A10,10 0 0,0 2,12A10,10 0 0,0 12,22A10,10 0 0,0 22,12A10,10 0 0,0 12,2M11,17H13V11H11V17Z",
  sun: "M12,7A5,5 0 0,1 17,12A5,5 0 0,1 12,17A5,5 0 0,1 7,12A5,5 0 0,1 12,7M12,9A3,3 0 0,0 9,12A3,3 0 0,0 12,15A3,3 0 0,0 15,12A3,3 0 0,0 12,9M12,2L14.39,5.42C13.65,5.15 12.84,5 12,5C11.16,5 10.35,5.15 9.61,5.42L12,2M3.34,7L7.5,6.65C6.9,7.16 6.36,7.78 5.94,8.5C5.5,9.24 5.25,10 5.11,10.79L3.34,7M3.36,17L5.12,13.23C5.26,14 5.53,14.78 5.95,15.5C6.37,16.24 6.91,16.86 7.5,17.37L3.36,17M20.65,7L18.88,10.79C18.74,10 18.47,9.23 18.05,8.5C17.63,7.78 17.1,7.15 16.5,6.64L20.65,7M20.64,17L16.5,17.36C17.09,16.85 17.62,16.22 18.04,15.5C18.46,14.77 18.73,14 18.87,13.21L20.64,17M12,22L9.59,18.56C10.33,18.83 11.14,19 12,19C12.82,19 13.63,18.83 14.37,18.56L12,22Z",
  moon: "M17.75,4.09L15.22,6.03L16.13,9.09L13.5,7.28L10.87,9.09L11.78,6.03L9.25,4.09L12.44,4L13.5,1L14.56,4L17.75,4.09M21.25,11L19.61,12.25L20.2,14.23L18.5,13.06L16.8,14.23L17.39,12.25L15.75,11L17.81,10.95L18.5,9L19.19,10.95L21.25,11M18.97,15.95C19.8,15.87 20.69,17.05 20.16,17.8C19.84,18.25 19.5,18.67 19.08,19.07C15.17,23 8.84,23 4.94,19.07C1.03,15.17 1.03,8.83 4.94,4.93C5.34,4.53 5.76,4.17 6.21,3.85C6.96,3.32 8.14,4.21 8.06,5.04C7.79,7.9 8.75,10.87 10.95,13.06C13.14,15.26 16.1,16.22 18.97,15.95M17.33,17.97C14.5,17.81 11.7,16.64 9.53,14.5C7.36,12.31 6.2,9.5 6.04,6.68C3.23,9.82 3.34,14.64 6.35,17.66C9.37,20.67 14.19,20.78 17.33,17.97Z",
  auto: "M12,2A10,10 0 0,0 2,12A10,10 0 0,0 12,22A10,10 0 0,0 22,12A10,10 0 0,0 12,2M12,4A8,8 0 0,1 20,12A8,8 0 0,1 12,20V4Z",
  logout: "M17 7L15.59 8.41L18.17 11H8V13H18.17L15.59 15.58L17 17L22 12M4 5H12V3H4C2.9 3 2 3.9 2 5V19C2 20.1 2.9 21 4 21H12V19H4V5Z",
};
const ic = (name, cls = "") => `<svg class="i ${cls}" viewBox="0 0 24 24" aria-hidden="true"><path d="${P[name]}"/></svg>`;

const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const $ = (sel, root = document) => root.querySelector(sel);
const app = () => document.getElementById("app");

const sentence = (s) => s.charAt(0).toUpperCase() + s.slice(1);

async function api(method, path, body, poll = false) {
  const opts = { method, headers: { "X-HassFleet": "1" }, credentials: "same-origin" };
  if (poll) opts.headers["X-HassFleet-Poll"] = "1";
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  let data = null;
  try { data = await res.json(); } catch (_) { /* empty */ }
  if (!res.ok) {
    if (res.status === 401 && S.me && S.me.logged_in && !path.startsWith("/api/login")) {
      S.me.logged_in = false;
      render();
    }
    const msg = (data && data.error) || `Request failed (${res.status})`;
    throw new Error(sentence(msg));
  }
  return data;
}

function toast(msg) {
  document.querySelectorAll(".toast").forEach((t) => t.remove());
  const t = document.createElement("div");
  t.className = "toast";
  t.setAttribute("role", "status");
  t.textContent = msg;
  document.body.appendChild(t);
  setTimeout(() => t.remove(), Math.min(12000, Math.max(4000, msg.length * 60)));
}

// dayText is a day in a sentence: "today", "3 days ago".
function dayText(iso) {
  const day = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate(), 12).getTime();
  const days = Math.round((day(new Date()) - day(new Date(iso))) / 86400000);
  return days <= 0 ? "today" : days === 1 ? "yesterday" : `${days} days ago`;
}

function ago(iso) {
  if (!iso) return "";
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  const d = new Date(iso);
  const today = new Date();
  const hm = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  if (d.toDateString() === today.toDateString()) return `Today ${hm}`;
  const y = new Date(today); y.setDate(today.getDate() - 1);
  if (d.toDateString() === y.toDateString()) return `Yesterday ${hm}`;
  const days = Math.floor(s / 86400);
  return days < 30 ? `${days} days ago` : d.toLocaleDateString();
}

// navigator.clipboard only exists on HTTPS and localhost; HassFleet is often
// opened over plain http://<ip>:8080, so fall back to a hidden textarea.
async function copyText(text, fallbackEl) {
  if (navigator.clipboard && window.isSecureContext) {
    try { await navigator.clipboard.writeText(text); return toast("Copied"); } catch (_) { /* try the fallback */ }
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.setAttribute("readonly", "");
  ta.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;opacity:0";
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try { ok = document.execCommand("copy"); } catch (_) { ok = false; }
  ta.remove();
  if (ok) return toast("Copied");
  if (fallbackEl) {
    const r = document.createRange();
    r.selectNodeContents(fallbackEl);
    const sel = getSelection(); sel.removeAllRanges(); sel.addRange(r);
  }
  toast("Press Ctrl+C to copy the selected text");
}

// ---- theme ------------------------------------------------------------------
const THEME_LABEL = { auto: "Follow system", light: "Light", dark: "Dark" };
const THEME_ICON = { auto: "auto", light: "sun", dark: "moon" };
function getTheme() { try { return localStorage.getItem("hf-theme") || "auto"; } catch (_) { return "auto"; } }
function setTheme(t) {
  try { if (t === "auto") localStorage.removeItem("hf-theme"); else localStorage.setItem("hf-theme", t); } catch (_) { /* not saved */ }
  if (t === "auto") document.documentElement.removeAttribute("data-theme");
  else document.documentElement.setAttribute("data-theme", t);
  const b = $("[data-a=theme]");
  if (b) { b.innerHTML = ic(THEME_ICON[t]); b.title = b.ariaLabel = `Theme: ${THEME_LABEL[t]} (click to change)`; }
}

function isLoopback(addr) {
  const host = String(addr || "").replace(/:\d+$/, "").replace(/^\[|\]$/g, "").toLowerCase();
  return host === "localhost" || host === "::1" || host.startsWith("127.");
}

// ---- state --------------------------------------------------------------

const S = {
  me: null,
  instances: [],
  selected: null,
  filter: "",
  pickedUpdates: {},   // instanceId -> Set(entity_id) the user unticked
  backupFirst: true,
  events: [],
  groups: [],
  users: null,
  settings: null,
  navOpen: false,
};

const MODE_LABEL = { app: "Connector app", docker: "Docker connector", direct: "Direct" };

function route() {
  const h = location.hash.replace(/^#\/?/, "");
  if (h.startsWith("instance/")) { S.detailId = decodeURIComponent(h.slice(9)); return "instance"; }
  if (h.startsWith("invite/")) { S.inviteToken = h.slice(7); return "invite"; }
  S.settingsTab = "";
  if (h === "users") { history.replaceState(null, "", "#/settings/people"); S.settingsTab = "people"; return "settings"; }
  if (h.startsWith("settings/")) {
    const tab = h.slice(9), sec = SETTINGS.find((x) => x.id === tab);
    if (sec && (!sec.admin || isAdmin())) S.settingsTab = tab;
    return "settings";
  }
  return ["fleet", "updates", "repairs", "activity", "settings"].includes(h) ? h : "fleet";
}

// The address to open an instance's own Home Assistant, if one is known:
// the one set by hand, then what Home Assistant reports about itself.
function haURL(i) {
  const st = i.status || {};
  for (const u of [i.open_url, st.external_url, st.remote_url, st.internal_url, i.url, st.local_url]) if (u && /^https?:\/\//i.test(u)) return u.replace(/\/+$/, "");
  return "";
}
function autoURL(i) { return haURL({ ...i, open_url: "" }); }

async function addressDialog(i) {
  const auto = autoURL(i);
  const d = openDialog("Home Assistant address", `
    <p class="muted" style="margin-top:0">The address you use to open ${esc(i.name)} in a browser. HassFleet uses it for <b>Open Home Assistant</b> and the links in Repairs.</p>
    <div class="field"><label for="oa">Address</label><input id="oa" type="url" maxlength="300" placeholder="${esc(auto || "https://….ui.nabu.casa or http://192.168.1.10:8123")}" value="${esc(i.open_url || "")}"></div>
    <p class="muted">${auto ? `Leave it empty to use <span class="mono">${esc(auto)}</span>, which Home Assistant reports.` : "Home Assistant does not report an address. Set one under Settings › System › Network there, or enter it here."}</p>`,
    `<button class="btn plain" data-r="0">Cancel</button><button class="btn filled" data-r="1">Save</button>`);
  $("#oa").focus();
  d.el.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r !== "1") return closeDialog();
    try {
      await api("PATCH", `/api/instances/${i.id}`, { open_url: $("#oa").value.trim() });
      closeDialog(); toast("Address saved"); refreshAll();
    } catch (err) { toast(err.message); }
  });
}
// tokenDialog replaces the access token of a direct instance.
async function tokenDialog(i) {
  const d = openDialog("Access token", `
    <p class="muted" style="margin-top:0">HassFleet connects to ${esc(i.name)} with a long-lived access token. Use one of an <b>administrator</b>: Home Assistant only shows repairs and logs to an administrator.</p>
    <ol class="steps"><li><div>Log in to that Home Assistant as an administrator.</div></li>
      <li><div>Open your profile › <b>Security</b> › <b>Long-lived access tokens</b> and create a token.</div></li>
      <li><div>Paste it below. HassFleet checks it before saving it, and you can delete the old token in Home Assistant afterwards.</div></li></ol>
    <div class="field"><label for="tk">New long-lived access token</label><textarea id="tk" spellcheck="false" autocomplete="off"></textarea><span class="hint">Stored encrypted.</span></div>`,
    `<button class="btn plain" data-r="0">Cancel</button><button class="btn filled" data-r="1">Save</button>`);
  $("#tk").focus();
  d.el.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r !== "1") return closeDialog();
    b.disabled = true; b.textContent = "Checking…";
    try {
      await api("PUT", `/api/instances/${i.id}/token`, { token: $("#tk").value.trim() });
      closeDialog(); toast("Token saved. HassFleet now connects with it."); refreshAll();
    } catch (err) { toast(err.message); b.disabled = false; b.textContent = "Save"; }
  });
}

// ---- restart ------------------------------------------------------------------------

const RESTART = {
  core: { icon: "restart", title: "Restart Home Assistant", text: "Checks the configuration first. Automations stop for about a minute.", ok: "Restart",
    confirm: "Home Assistant checks its configuration and restarts. Automations stop for about a minute. HassFleet waits until it is back and tells you." },
  safe_mode: { icon: "lifebuoy", title: "Restart in safe mode", text: "Without custom integrations and themes, to find out what breaks.", ok: "Restart in safe mode",
    confirm: "Home Assistant restarts without custom integrations, custom cards and themes. Restart it normally afterwards to get them back." },
  host: { icon: "autorenew", title: "Reboot the machine", text: "Restarts the whole device with all apps. A few minutes.", ok: "Reboot",
    confirm: "The whole machine restarts, with Home Assistant and all apps. HassFleet checks the configuration first, waits until it is back and tells you." },
};
const RESTARTING = { core: "Restarting Home Assistant", safe_mode: "Restarting in safe mode", host: "Rebooting the machine" };
const canReboot = (i) => i.status && ["Home Assistant OS", "Supervised"].includes(i.status.install_type);
const canRestartNow = (i) => can(i, "update") && i.online && i.status && !i.restarting && !i.updating;

// restartDialog asks what to restart. With one instance it restarts that
// one; with more it asks which, and restarts them one after another.
function restartDialog(list) {
  const one = list.length === 1;
  const kinds = ["core", "safe_mode"].concat(list.some(canReboot) ? ["host"] : []);
  const row = (k) => `<button class="li click" data-k="${k}"><span class="avatar-ic blue">${ic(RESTART[k].icon)}</span><span class="txt"><span class="t1" style="display:block">${RESTART[k].title}</span><span class="t2" style="display:block">${RESTART[k].text}</span></span><span class="chev">${ic("chevron")}</span></button>`;
  const d = openDialog(one ? `Restart ${esc(list[0].name)}` : "Restart instances", `
    <div class="opts">${kinds.filter((k) => k !== "host").map(row).join("")}${kinds.includes("host") ? `<div class="sechead">Machine</div>${row("host")}` : ""}</div>`, "");
  d.body.classList.add("flush");
  d.el.addEventListener("click", (e) => {
    const b = e.target.closest("[data-k]");
    if (b) one ? restartConfirm(list[0], b.dataset.k) : restartPick(list, b.dataset.k);
  });
}

function restartConfirm(i, kind) {
  const r = RESTART[kind];
  const d = openDialog(`${esc(r.ok)} ${esc(i.name)}?`, `<p style="margin-top:0">${r.confirm}</p>`,
    `<button class="btn plain" data-r="0">Cancel</button><button class="btn filled" data-r="1">${esc(r.ok)}</button>`);
  d.el.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r !== "1") return closeDialog();
    b.disabled = true; b.textContent = kind === "host" ? "Checking…" : "Asking…";
    try {
      await api("POST", `/api/instances/${i.id}/restart`, { kind });
      closeDialog(); toast(`${RESTARTING[kind]} on ${i.name}. HassFleet tells you when it is back.`); refreshAll();
    } catch (err) { closeDialog(); toast(err.message); }
  });
}

function restartPick(list, kind) {
  const r = RESTART[kind];
  const ok = (i) => canRestartNow(i) && (kind !== "host" || canReboot(i));
  const why = (i) => !i.online ? "offline" : i.restarting ? "already restarting" : i.updating ? "updating" : kind === "host" && !canReboot(i) ? "cannot reboot from Home Assistant" : "";
  const d = openDialog(esc(r.title), `
    <p style="margin-top:0">${r.confirm} HassFleet does them <b>one at a time</b>: the next starts when the one before is back, and if one does not come back it stops.</p>
    <div class="picks">${list.map((i) => `<label class="li short"><input type="checkbox" value="${esc(i.id)}" ${ok(i) ? "checked" : "disabled"}><span class="txt"><span class="t1" style="display:block">${esc(i.name)}</span>${ok(i) ? "" : `<span class="t2" style="display:block">${esc(why(i))}</span>`}</span></label>`).join("")}</div>`,
    `<button class="btn plain" data-r="0">Cancel</button><button class="btn filled" data-r="1"></button>`);
  const go = d.actions.querySelector('[data-r="1"]');
  const sync = () => { const n = d.body.querySelectorAll("input:checked").length; go.disabled = !n; go.textContent = n > 1 ? `${r.ok} ${n} one by one` : `${r.ok}${n ? " 1" : ""}`; };
  sync();
  d.body.addEventListener("change", sync);
  d.el.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r !== "1") return closeDialog();
    const ids = [...d.body.querySelectorAll("input:checked")].map((x) => x.value);
    b.disabled = true;
    try {
      await api("POST", "/api/restart", { kind, ids });
      closeDialog(); toast(`${RESTARTING[kind]} on ${ids.length} instance${ids.length === 1 ? "" : "s"}, one at a time. See Activity for how it went.`); refreshAll();
    } catch (err) { closeDialog(); toast(err.message); }
  });
}

function restartBanner(i) {
  const r = i.restarting;
  if (!r) return "";
  const t = r.queued ? "Waiting to restart…" : `${RESTARTING[r.kind] || "Restarting"}…`;
  const sub = r.queued ? "It restarts when the instance before it is back." : `Asked ${esc(ago(r.since))} · HassFleet waits until it answers again`;
  return `<div class="state-bar">${ic("autorenew")}<div><div class="t1">${t}</div><div class="muted">${sub}</div></div></div>`;
}

// ---- backups ----------------------------------------------------------------------

const BACKUP = {
  auto: { title: "Like the automatic backups", text: "Same contents, locations and encryption key as set in Home Assistant." },
  core: { title: "Home Assistant only", text: "Settings and history, without apps and media. Quicker." },
};
const canBackupNow = (i) => can(i, "update") && i.online && i.status && i.status.backup.available && !i.status.backup.busy && !i.backing_up && !i.restarting && !i.updating;
const backupWhy = (i) => !i.online ? "offline" : !i.status || !i.status.backup.available ? "cannot make backups from here" : i.backing_up || i.status.backup.busy ? "already making a backup" : i.restarting ? "restarting" : i.updating ? "updating" : "";
const copiesHint = (i) => i.mode === "docker"
  ? "First allow it on the instance: give the connector container HASSFLEET_BACKUP_COPIES=true."
  : "First allow it on the instance: turn on Allow backup copies in the HassFleet Connector app's configuration there.";
function keepText() {
  const n = S.settings && S.settings.keep_copies;
  return !n ? "the newest few" : n === 1 ? "only the newest" : `the newest ${n}`;
}
function sizeText(n) {
  if (n >= 1 << 30) return `${(n / (1 << 30)).toFixed(1)} GB`;
  if (n >= 1 << 20) return `${Math.round(n / (1 << 20))} MB`;
  if (n >= 1024) return `${Math.round(n / 1024)} kB`;
  return `${n} bytes`;
}

// backupDialog asks what to back up. With one instance it backs up that one;
// with more it asks which, and backs them up one after another.
function backupDialog(list) {
  const one = list.length === 1;
  const ok = (i) => canBackupNow(i);
  const anyCopies = list.some((i) => i.copies_allowed);
  const d = openDialog(one ? `Back up ${esc(list[0].name)}` : "Back up instances", `
    ${Object.entries(BACKUP).map(([k, b], n) => `<label class="radio"><input type="radio" name="bk" value="${k}" ${n ? "" : "checked"}><span><span class="t1">${b.title}</span><span class="muted">${b.text}</span></span></label>`).join("")}
    ${one ? "" : `<div class="sub">Instances</div><div class="picks">${list.map((i) => `<label class="li short"><input type="checkbox" name="inst" value="${esc(i.id)}" ${ok(i) ? "checked" : "disabled"}><span class="txt"><span class="t1" style="display:block">${esc(i.name)}</span>${ok(i) ? "" : `<span class="t2" style="display:block">${esc(backupWhy(i))}</span>`}</span></label>`).join("")}</div>`}
    <label class="check"><input type="checkbox" id="bk-copy" ${anyCopies ? "" : "disabled"}>Also keep a copy in HassFleet</label>
    <p class="muted small">${anyCopies ? "An encrypted backup stays encrypted with the instance's backup key: HassFleet cannot open it, so keep that key." : esc(copiesHint(list[0]))}</p>
    ${one ? "" : `<p class="muted small">HassFleet does them <b>one at a time</b>. If one fails, the next still goes ahead.</p>`}`,
    `<button class="btn plain" data-r="0">Cancel</button><button class="btn filled" data-r="1">Back up</button>`);
  const go = d.actions.querySelector('[data-r="1"]');
  const sync = () => {
    if (one) return;
    const n = d.body.querySelectorAll("input[name=inst]:checked").length;
    go.disabled = !n; go.textContent = n > 1 ? `Back up ${n} one by one` : "Back up";
  };
  sync();
  d.body.addEventListener("change", sync);
  d.el.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r !== "1") return closeDialog();
    const kind = d.body.querySelector("input[name=bk]:checked").value;
    const copy = $("#bk-copy").checked;
    b.disabled = true; b.textContent = "Asking…";
    try {
      if (one) {
        await api("POST", `/api/instances/${list[0].id}/backup`, { kind, copy });
        toast(`Making a backup of ${list[0].name}. Activity tells you when it is done.`);
      } else {
        const ids = [...d.body.querySelectorAll("input[name=inst]:checked")].map((x) => x.value);
        await api("POST", "/api/backup", { kind, copy, ids });
        toast(`Backing up ${ids.length} instance${ids.length === 1 ? "" : "s"}, one at a time. See Activity for how it went.`);
      }
      closeDialog(); refreshAll();
    } catch (err) { closeDialog(); toast(err.message); }
  });
}

function backupBanner(i) {
  const b = i.backing_up;
  if (!b) return "";
  const t = b.queued ? "Waiting to back up…" : "Making a backup…";
  const sub = b.queued ? "It starts when the instance before it is done." : `Started ${esc(ago(b.since))} · ${esc(BACKUP[b.kind] ? BACKUP[b.kind].title.toLowerCase() : "")}${b.copy ? " · a copy follows" : ""}`;
  return `<div class="state-bar">${ic("backup")}<div><div class="t1">${t}</div><div class="muted">${sub}</div></div></div>`;
}

// ---- health -----------------------------------------------------------------------

const DISK_FULL = 90, BATTERY_LOW = 20;
function diskPct(i) {
  const h = i.status && i.status.host;
  return h && h.disk_total ? Math.min(100, Math.round((h.disk_used / h.disk_total) * 100)) : null;
}
// healthSummary: a short word on disk, devices and batteries, or null when
// HassFleet knows none of them.
function healthSummary(i) {
  const st = i.status;
  if (!st) return null;
  const h = st.health, disk = diskPct(i);
  if (!h && disk === null) return null;
  const parts = [];
  let level = "ok";
  if (disk !== null && disk >= DISK_FULL) { parts.push(`Disk ${disk}%`); level = "bad"; }
  else if (disk !== null && disk >= 80) { parts.push(`Disk ${disk}%`); level = "warn"; }
  const down = h ? h.unavailable.length : 0, low = h ? h.low_battery.length : 0;
  if (down) { parts.push(`${down} device${down === 1 ? "" : "s"}`); if (level === "ok") level = "warn"; }
  if (low) { parts.push(`${low} batter${low === 1 ? "y" : "ies"}`); if (level === "ok") level = "warn"; }
  return { level, text: parts.length ? parts.join(" · ") : "Good" };
}
function healthCell(i) {
  const h = healthSummary(i);
  if (!h) return `<span class="muted">–</span>`;
  if (h.level === "ok") return `<span class="muted">${ic("ok", "s")}Good</span>`;
  return `<span class="st ${h.level === "bad" ? "err" : "warn"}">${ic("alert", "s")}${esc(h.text)}</span>`;
}

function meterRow(label, text, pct, warnAt) {
  const lvl = pct >= DISK_FULL ? "high" : warnAt && pct >= warnAt ? "mid" : "";
  return [label, `<span class="${lvl === "high" ? "err-text" : lvl === "mid" ? "warn-text" : ""}">${text}</span><div class="meter ${lvl}"><span style="width:${pct}%"></span></div>`];
}

function healthCard(i) {
  const st = i.status;
  if (!st) return kvCard("Health", []);
  const h = st.health, host = st.host, s = h && h.stats;
  const rows = [];
  if (host && host.disk_total) {
    const pct = diskPct(i);
    rows.push(meterRow("Disk", `${gb(host.disk_used)} of ${gb(host.disk_total)} used (${pct}%)`, pct, 80));
  }
  if (s) {
    const mp = Math.round(s.memory_percent);
    rows.push(meterRow("Memory", `${gb(s.memory_used / 1024)} of ${gb(s.memory_limit / 1024)} used by Home Assistant (${mp}%)`, mp, 80));
    const cp = Math.min(100, Math.round(s.cpu_percent));
    rows.push(meterRow("Processor", `${cp}% used by Home Assistant`, cp, 80));
  }
  const body = rows.map(([k, v]) => `<div class="k">${k}</div><div>${v}</div>`).join("");
  let lists = "";
  const old = !h && i.mode !== "direct";
  if (h) {
    const shown = 6;
    const more = (n) => n > shown ? `<div class="empty">and ${n - shown} more</div>` : "";
    if (h.unavailable.length) lists += `<div class="sub">Devices not responding (${h.unavailable.length})</div>` + h.unavailable.slice(0, shown).map((d) =>
      `<div class="li short"><span class="avatar-ic red">${ic("offline")}</span><div class="txt"><div class="t1">${esc(d.name)}</div><div class="t2">${[d.integration, d.since && !d.since.startsWith("0001") ? `since ${ago(d.since).replace(/ ago$/, "")}` : ""].filter(Boolean).map(esc).join(" · ")}</div></div></div>`).join("") + more(h.unavailable.length);
    if (h.low_battery.length) lists += `<div class="sub">Batteries low (${h.low_battery.length})</div>` + h.low_battery.slice(0, shown).map((b) =>
      `<div class="li short"><span class="avatar-ic ${b.level >= 0 && b.level <= 10 || b.level < 0 ? "red" : ""}">${ic("battery")}</span><div class="txt"><div class="t1">${esc(b.name)}</div><div class="t2">${[b.level >= 0 ? `${b.level}%` : "Low", b.integration].filter(Boolean).map(esc).join(" · ")}</div></div></div>`).join("") + more(h.low_battery.length);
    if (!h.unavailable.length && !h.low_battery.length) lists = `<div class="li short"><span class="avatar-ic blue">${ic("ok")}</span><div class="txt"><div class="t1">All devices respond</div><div class="t2">No battery is at ${BATTERY_LOW}% or lower</div></div></div>`;
  }
  let note = "";
  if (old) note = "Update the HassFleet Connector on this instance to 0.9.0 to see devices, batteries and memory use.";
  else if (h && !s && st.supervisor_version) note = "Update the HassFleet Connector app to 0.9.0 and restart it to see memory and processor use.";
  else if (h && !s) note = "Memory and processor use are only shown on Home Assistant OS and Supervised, through the connector app.";
  const foot = `<div class="card-actions"><span class="muted">${note ? esc(note) : `Alert at ${DISK_FULL}% disk and ${BATTERY_LOW}% battery`}</span>${isAdmin() ? `<div class="right"><a class="btn plain" href="#/settings/notifications">Notifications</a></div>` : ""}</div>`;
  return `<section class="card"><h2>Health</h2>${body ? `<div class="kv">${body}</div>` : ""}${lists}${!body && !lists ? `<div class="empty">No data yet.</div>` : ""}${foot}</section>`;
}

// ---- log --------------------------------------------------------------------------

function logListHtml(logs) {
  const when = (l) => `${esc(ago(l.time))}${l.count > 1 ? ` · ${l.count}×` : ""}`;
  return `<div class="logs">${logs.map((l) => `
    <div class="log"><div class="lh"><span class="lvl ${/^warn/i.test(l.level) ? "w" : ""}">${esc(l.level)}</span><span class="lg">${esc(l.logger)}</span><span class="cnt">${when(l)}</span></div>
      <div class="msg">${esc(l.message)}</div>
      ${l.source ? `<div class="src">${esc(l.source)}</div>` : ""}
      ${l.exception ? `<details><summary>Traceback</summary><pre class="msg">${esc(l.exception)}</pre></details>` : ""}</div>`).join("")}</div>`;
}

function logCard(i) {
  const st = i.status;
  if (!st) return `<section class="card wide"><h2>Log</h2><div class="empty">No data yet.</div></section>`;
  const lg = st.log;
  const base = haURL(i);
  if (!lg) {
    const why = st.not_admin ? "Home Assistant only shows the log to an administrator." : i.mode !== "direct" ? "Update the HassFleet Connector on this instance to 0.9.0 to see the log here." : "The log could not be read.";
    return `<section class="card wide"><h2>Log</h2><div class="empty">${esc(why)}</div></section>`;
  }
  const total = lg.errors + lg.warnings;
  const body = total ? `<div class="card-content"><div class="pills"><span class="pill ${lg.errors ? "e" : ""}">Errors ${lg.errors}</span><span class="pill ${lg.warnings ? "w" : ""}">Warnings ${lg.warnings}</span></div>${logListHtml(lg.recent)}</div>`
    : `<div class="li short"><span class="avatar-ic blue">${ic("ok")}</span><div class="txt"><div class="t1">No warnings or errors</div><div class="t2">Since Home Assistant last started</div></div></div>`;
  return `<section class="card wide"><h2>Log</h2>${body}
    <div class="card-actions"><span class="muted">Since Home Assistant last started</span><div class="right">
      ${total > lg.recent.length ? `<button class="btn plain" data-a="logs" data-id="${esc(i.id)}">Show all ${total}</button>` : ""}
      ${base ? `<a class="btn plain" href="${esc(base)}/config/logs" target="_blank" rel="noopener">${ic("open", "xs")}Logs in Home Assistant</a>` : ""}
    </div></div></section>`;
}

async function logDialog(i) {
  const d = openDialog(`Log of ${esc(i.name)}`, `<div class="empty">Loading…</div>`, `<button class="btn plain left" data-r="copy" disabled>${ic("copy", "xs")}Copy</button><button class="btn filled" data-r="0">Close</button>`);
  d.el.querySelector(".dialog").classList.add("wide-dialog");
  let logs = [];
  try {
    logs = await api("GET", `/api/instances/${i.id}/logs`);
    if (!$("#dialog")) return;
    d.body.innerHTML = logs.length ? logListHtml(logs) : `<p class="muted">No warnings or errors since Home Assistant last started.</p>`;
    d.actions.querySelector("[data-r=copy]").disabled = !logs.length;
  } catch (err) {
    d.body.innerHTML = `<p class="err-text">${esc(err.message)}</p>`;
  }
  d.el.addEventListener("click", (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r === "copy") {
      copyText(logs.map((l) => [`${l.level} ${new Date(l.time).toLocaleString()}${l.count > 1 ? ` (${l.count}×)` : ""} ${l.logger}${l.source ? ` (${l.source})` : ""}`, l.message, l.exception].filter(Boolean).join("\n")).join("\n\n"));
      return;
    }
    closeDialog();
  });
}

// ---- backups card -----------------------------------------------------------------

// copyCheck says whether a copy can be used, and when HassFleet last looked.
function copyCheck(c) {
  if (c.problem) return `<div class="t2 err-text">Damaged: ${esc(c.problem)}</div>`;
  if (!c.checked_at) return `<div class="t2">Not checked yet</div>`;
  return `<div class="t2 copy-ok">${ic("check", "xs")}Complete, checked ${esc(dayText(c.checked_at))}</div>`;
}

// copiesDropped is how many copies go when each instance keeps a number of
// them. Damaged copies do not count, like in splitCopies in backup.go.
function copiesDropped(copies, keep) {
  let good = 0, bad = 0, drop = 0;
  for (const c of copies) {
    if (good >= keep || (c.problem && bad >= keep)) drop++;
    else if (c.problem) bad++;
    else good++;
  }
  return drop;
}

function backupsCard(i) {
  const st = i.status;
  if (!st) return kvCard("Backups", []);
  const b = st.backup;
  if (!b.available) return kvCard("Backups", [["Backups", "Not available on this installation"]]);
  const newest = (b.backups || [])[0];
  const rows = [
    ["Last backup", b.last_backup ? `<span class="${i.backup_overdue ? "err-text" : ""}">${esc(ago(b.last_backup))}${newest ? ` · ${newest.automatic ? "automatic" : "manual"}` : ""}</span>` : `<span class="err-text">None yet</span>`],
    ["In Home Assistant", `${b.count} backup${b.count === 1 ? "" : "s"}${newest && newest.size ? ` · newest ${sizeText(newest.size)}` : ""}`],
  ];
  if (b.busy && !i.backing_up) rows.push(["Now", "Home Assistant is making a backup"]);
  if (b.last_failed) rows.push(["Last attempt", `<span class="err-text">Failed: ${esc(b.last_failed)}</span>`]);
  const copies = i.copies || [];
  let list = `<div class="sub">Copies in HassFleet (${copies.length})</div>`;
  if (i.copying) list += `<div class="li short"><span class="avatar-ic blue"><span class="spinner"></span></span><div class="txt"><div class="t1">Copying a backup…</div><div class="t2">This can take a while for a large backup</div></div></div>`;
  list += copies.map((c) => `<div class="li short"><span class="avatar-ic ${c.problem ? "red" : "blue"}">${ic(c.problem ? "alert" : "backup")}</span><div class="txt"><div class="t1">${esc(new Date(c.date).toLocaleString([], { dateStyle: "medium", timeStyle: "short" }))}</div>
      <div class="t2">${c.automatic ? "Automatic" : "Manual"} · ${sizeText(c.size)} · ${c.protected ? "encrypted" : `<span class="warn-text">not encrypted</span>`}</div>${copyCheck(c)}</div>
      ${can(i, "manage") ? `<a class="icon-btn" href="/api/instances/${encodeURIComponent(i.id)}/copies/${encodeURIComponent(c.id)}" download aria-label="Download this copy" title="Download">${ic("download")}</a>` : ""}</div>`).join("");
  if (!copies.length && !i.copying) list += `<div class="empty">${i.copy_backups ? "The next backup is copied here." : "None. HassFleet can keep copies of new backups, off the instance."}</div>`;
  let toggle = "";
  if (can(i, "manage")) {
    toggle = `<div class="card-content"><div class="switch-row"><button class="switch" role="switch" aria-checked="${!!i.copy_backups}" aria-label="Copy every new backup to HassFleet" data-a="copy-toggle" data-id="${esc(i.id)}"></button><span>Copy every new backup to HassFleet</span></div>
      ${i.copy_backups && !i.copies_allowed ? `<p class="form-warn small" style="margin:8px 0 0">${esc(copiesHint(i))}</p>` : ""}</div>`;
  }
  return `<section class="card"><h2>Backups</h2><div class="kv">${rows.map(([k, v]) => `<div class="k">${k}</div><div>${v}</div>`).join("")}</div>${list}${toggle}
    <div class="card-actions"><span class="muted">${isAdmin() && S.settings && S.settings.keep_copies ? `HassFleet keeps ${keepText()}` : ""}</span><div class="right">
      ${can(i, "update") ? `<button class="btn filled" data-a="backup" data-id="${esc(i.id)}" ${canBackupNow(i) ? "" : "disabled"}>${ic("backup", "xs")}Back up now…</button>` : ""}
    </div></div></section>`;
}

// ---- opening Home Assistant through HassFleet ------------------------------------------

const canOpenThrough = (i) => !!(i.open && i.open.domain && i.open.allowed && i.open.on && i.online);
// before tells whether version a is older than b; unknown versions are not.
function before(a, b) {
  const p = (v) => /^\d+\.\d+\.\d+/.test(v || "") ? v.split(".").map((x) => parseInt(x, 10)) : null;
  const x = p(a), y = p(b);
  if (!x || !y) return false;
  for (let n = 0; n < 3; n++) if (x[n] !== y[n]) return x[n] < y[n];
  return false;
}

async function openThrough(i) {
  // The window opens right at the click, or the browser blocks it.
  const w = window.open("", "_blank");
  if (w) w.opener = null;
  try {
    const { url } = await api("POST", `/api/instances/${encodeURIComponent(i.id)}/open`);
    if (w) w.location.replace(url);
    else openDialog(`Open ${esc(i.name)}`, `<p style="margin:0">Your browser blocked the new window. This link works once, for a minute.</p>`, `<a class="btn filled" href="${esc(url)}" target="_blank" rel="noopener noreferrer">${ic("open", "xs")}Open Home Assistant</a>`);
    setTimeout(() => refreshAll(true), 3000);
  } catch (err) { if (w) w.close(); toast(err.message); refreshAll(true); }
}

function openCard(i) {
  const o = i.open, name = esc(i.name);
  if (!o) return "";
  const card = (body, foot) => `<section class="card"><h2>Open through HassFleet</h2>${body}${foot || ""}</section>`;
  const why = (icon, title, text) => `<div class="li short" style="align-items:flex-start"><span class="avatar-ic">${ic(icon)}</span><div class="txt"><div class="t1">${title}</div><div class="t2">${text}</div></div></div>`;
  if (!o.domain) return card(why("lan", "No domain yet", isAdmin() ? `Set the domain for instances under <a href="#/settings/connectors">Settings › Connectors</a> first.` : "An admin has to set the domain for instances first, under Settings › Connectors."));
  if (!i.online && !o.on) return card(why("offline", `${name} is offline`, "HassFleet knows whether opening is allowed when the connector is back."));
  if (i.online && !o.allowed) {
    const how = i.mode === "docker" ? `Start the connector on ${name} with <span class="mono">HASSFLEET_ALLOW_OPENING=true</span>.` : `Turn on <b style="font-weight:500">Allow opening from HassFleet</b> in the connector's configuration on ${name}, and restart the connector.`;
    return card(why("lan", "Not allowed on this instance", `${before(i.connector_version, "0.12.0") ? "Update the connector to 0.12.0 first. " : ""}${how} HassFleet cannot turn it on itself.`));
  }
  const sw = `<div class="card-content"><div class="switch-row"><button class="switch" role="switch" aria-checked="${o.on}" aria-label="Open ${name} through HassFleet" data-a="open-toggle" data-id="${esc(i.id)}"></button><span>Open ${name} through HassFleet</span></div>
    ${o.on ? "" : `<p class="muted" style="margin:12px 0 0">People who may manage ${name} can then open its Home Assistant from here, also from outside. They still sign in to Home Assistant itself.</p>`}</div>`;
  if (!o.on) return card(sw);
  const at = (t) => { const d = new Date(t), hm = d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" }); return d.toDateString() === new Date().toDateString() ? hm : `${dayShort(d)}, ${hm}`; };
  const rows = [
    ["Allowed by", o.allowed ? `The connector on ${name}${o.since ? ` <span class="muted">· on since ${dayShort(new Date(o.since))}</span>` : ""}` : `<span class="muted">Not known while ${name} is offline</span>`],
    ["Address", `<span class="mono">${esc(o.address.replace(/^https?:\/\//, ""))}</span>`],
    ["Who", `People who may manage ${name}`],
    ["Open now", o.now.length ? o.now.map((n) => `<div>${n.name === S.me.user.username ? "You" : esc(n.name)} · since ${at(n.since)}</div>`).join("") : "Nobody"],
  ];
  return card(sw + `<div class="kv">${rows.map(([k, v]) => `<div class="k">${k}</div><div>${v}</div>`).join("")}</div>`,
    `<div class="card-actions"><span class="muted">You still sign in to Home Assistant itself</span><div class="right">${o.now.length ? `<button class="btn plain" data-a="open-close" data-id="${esc(i.id)}">Close all</button>` : ""}<button class="btn filled" data-a="open-through" data-id="${esc(i.id)}" ${canOpenThrough(i) ? "" : "disabled"}>${ic("open", "xs")}Open</button></div></div>`);
}

function openHA(i) { const u = haURL(i); if (u) window.open(u, "_blank", "noopener"); }

// loadRouteData fetches what the current page shows beyond the instances.
async function loadRouteData() {
  const r = route();
  if (r === "settings") await loadSettings();
  if (r === "settings" && S.settingsTab === "people") await loadUsers();
  if (r === "settings" && S.settingsTab === "notifications") await loadNotify();
  if (r === "activity" || r === "instance") S.events = await api("GET", "/api/events").catch(() => []);
  if (r === "instance") await loadHistory(S.detailId);
  if (r === "instance" && isAdmin() && !S.settings) S.settings = await api("GET", "/api/settings").catch(() => null);
}

async function loadMe() { S.me = await api("GET", "/api/state"); }
async function loadInstances(poll = false) {
  [S.instances, S.groups] = await Promise.all([api("GET", "/api/instances", undefined, poll), api("GET", "/api/groups", undefined, poll)]);
  if (S.selected && !S.instances.find((i) => i.id === S.selected)) S.selected = null;
  if (!S.selected && S.instances.length) S.selected = S.instances[0].id;
}

// ---- top level render -----------------------------------------------------

function render() {
  const me = S.me;
  if (!me) return;
  closeMenu();
  if (!me.has_admin) return renderSetup(1);
  if (me.auth_state === "enroll") return renderEnroll(!me.setup_done);
  if (me.auth_state === "mfa") return renderMFA();
  if (route() === "invite") return renderInvite(S.inviteToken);
  if (!me.logged_in) return renderLogin();
  if (!me.setup_done) return renderSetup(Math.min((me.setup_step || 1) + 2, 4));
  renderShell();
}

// ---- login ----------------------------------------------------------------

function passkeysAvailable() {
  return !!(window.PublicKeyCredential && window.isSecureContext && !/^[\d.]+$|:/.test(location.hostname));
}

function onboardCard(id, body, actions) {
  return `<div class="onboard"><form class="card" id="${id}" autocomplete="on">
    <div class="brand"><img src="icon.svg" alt="">HassFleet</div>
    <div class="card-content">${body}</div>
    <div class="card-actions">${actions}</div>
  </form></div>`;
}

async function afterSignIn() {
  await loadMe();
  if (S.me.logged_in && S.me.setup_done) {
    await loadInstances();
    await loadRouteData();
  }
  render();
  if (S.me.logged_in && S.me.setup_done) showWhatsNew();
}

async function signOutPending() {
  await api("POST", "/api/logout").catch(() => {});
  await loadMe();
  render();
}

function renderLogin(error = "") {
  app().innerHTML = onboardCard("login-form", `
      <p class="muted" style="margin-top:0">Log in to manage your Home Assistant instances.</p>
      ${error ? `<p class="form-error">${esc(error)}</p>` : ""}
      <div class="field"><label for="lu">Username</label><input id="lu" autocomplete="username" required></div>
      <div class="field"><label for="lp">Password</label><input id="lp" type="password" autocomplete="current-password" required></div>`,
    `${passkeysAvailable() ? `<button class="btn plain" type="button" id="pk-login">${ic("key", "xs")}Sign in with a passkey</button>` : "<span></span>"}
     <div class="right"><button class="btn filled" type="submit">Log in</button></div>`);
  $("#lu").focus();
  $("#login-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await api("POST", "/api/login", { username: $("#lu").value.trim(), password: $("#lp").value });
      await afterSignIn();
    } catch (err) { renderLogin(err.message); }
  });
  const pk = $("#pk-login");
  if (pk) pk.onclick = async () => {
    try {
      const begin = await api("POST", "/api/login/passkey/begin");
      const cred = await navigator.credentials.get({ publicKey: requestOptions(begin.options.publicKey) });
      await api("POST", `/api/login/passkey/finish?token=${encodeURIComponent(begin.token)}`, assertionJSON(cred));
      await afterSignIn();
    } catch (err) { if (err.name !== "NotAllowedError") renderLogin(err.message); }
  };
}

function renderMFA(error = "", recovery = false) {
  app().innerHTML = onboardCard("mfa-form", `
      <h2 style="margin:0 0 8px;font-size:24px;font-weight:400">Two-factor sign-in</h2>
      <p class="muted" style="margin-top:0">${recovery ? "Enter one of your recovery codes. Each code works once." : "Open your authenticator app and enter the 6-digit code for HassFleet."}</p>
      ${error ? `<p class="form-error">${esc(error)}</p>` : ""}
      <div class="field"><label for="mc">${recovery ? "Recovery code" : "Code"}</label>
        <input id="mc" ${recovery ? `autocomplete="off" placeholder="xxxx-xxxx"` : `inputmode="numeric" autocomplete="one-time-code" maxlength="6" placeholder="123456"`} spellcheck="false" required></div>`,
    `<button class="btn plain" type="button" id="mfa-switch">${recovery ? "Use the authenticator app" : "Use a recovery code"}</button>
     <div class="right"><button class="btn plain" type="button" id="mfa-cancel">Cancel</button><button class="btn filled" type="submit">Verify</button></div>`);
  $("#mc").focus();
  $("#mfa-switch").onclick = () => renderMFA("", !recovery);
  $("#mfa-cancel").onclick = signOutPending;
  $("#mfa-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const r = await api("POST", "/api/login/mfa", { code: $("#mc").value.trim() });
      if (r.recovery_left !== undefined) toast(`Recovery code used. ${r.recovery_left} left${r.recovery_left < 3 ? "; make new ones in Settings" : ""}.`);
      await afterSignIn();
    } catch (err) {
      await loadMe().catch(() => {});
      if (S.me.auth_state !== "mfa") return renderLogin("Too many wrong codes. Log in again.");
      renderMFA(err.message, recovery);
    }
  });
}

// Sets up the authenticator app: during first-run setup, or at the first
// login after upgrading from a version without two-factor sign-in.
async function renderEnroll(inSetup) {
  let t;
  try { t = await api("POST", "/api/2fa/begin", {}); }
  catch (_) { await loadMe().catch(() => {}); return render(); }
  const body = `
    <p class="muted" style="margin-top:0">HassFleet can update every Home Assistant you manage, so a password alone is not enough. Use an authenticator app such as Google Authenticator, Microsoft Authenticator, 1Password, Bitwarden or Aegis.</p>
    <ol class="steps">
      <li><div>Scan this QR code with the app.
        <div class="qr"><img src="${esc(t.qr)}" alt="QR code for the authenticator app" width="180" height="180"></div>
        <div class="muted" style="font-size:12px">Can't scan? Enter this key: <span class="mono" id="tsecret">${esc(t.secret.replace(/(.{4})/g, "$1 ").trim())}</span>
          <button class="icon-btn sm" type="button" data-copy-secret aria-label="Copy key">${ic("copy", "s")}</button></div></div></li>
      <li><div>Enter the 6-digit code the app shows.
        <div class="field" style="margin-top:8px"><label for="ec">Code</label><input id="ec" inputmode="numeric" autocomplete="one-time-code" maxlength="6" placeholder="123456" required></div>
        <p class="form-error" id="ec-err" hidden></p></div></li>
    </ol>`;
  const title = "Secure your account";
  if (inSetup) {
    app().innerHTML = setupFrame(2, title, `<form id="enroll-form">${body}</form>`,
      `<span class="muted">Step 2 of 5</span><div class="right"><button class="btn filled" type="submit" form="enroll-form">Verify</button></div>`);
  } else {
    app().innerHTML = onboardCard("enroll-form", `<h2 style="margin:0 0 8px;font-size:24px;font-weight:400">${title}</h2>${body}`,
      `<button class="btn plain" type="button" id="en-cancel">Log out</button><div class="right"><button class="btn filled" type="submit">Verify</button></div>`);
    $("#en-cancel").onclick = signOutPending;
  }
  $("#ec").focus();
  $("[data-copy-secret]").onclick = () => copyText(t.secret, $("#tsecret"));
  $("#enroll-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const r = await api("POST", "/api/2fa/confirm", { code: $("#ec").value.trim() });
      showRecoveryCodes(r.recovery_codes, inSetup);
    } catch (err) {
      const box = $("#ec-err");
      box.textContent = err.message; box.hidden = false;
    }
  });
}

function recoveryBlock(codes) {
  return `<div class="recovery mono" id="rcodes">${codes.map((c) => `<span>${esc(c)}</span>`).join("")}</div>
    <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px">
      <button class="btn outlined" type="button" data-rc="copy">${ic("copy", "xs")}Copy</button>
      <button class="btn outlined" type="button" data-rc="download">${ic("download", "xs")}Download</button>
    </div>`;
}

function wireRecovery(root, codes) {
  root.querySelector("[data-rc=copy]").onclick = () => copyText(codes.join("\n"), root.querySelector("#rcodes"));
  root.querySelector("[data-rc=download]").onclick = () => {
    const blob = new Blob([`HassFleet recovery codes (${location.host})\nEach code works once.\n\n${codes.join("\n")}\n`], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob); a.download = "hassfleet-recovery-codes.txt"; a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  };
}

function showRecoveryCodes(codes, inSetup) {
  const body = `
    <p class="muted" style="margin-top:0">If you lose your phone, these codes let you sign in. Each works once. Store them somewhere safe, such as your password manager.</p>
    ${recoveryBlock(codes)}
    <label class="check" style="margin-top:16px"><input type="checkbox" id="rc-ok"> I have saved these codes</label>`;
  const actions = `${inSetup ? `<span class="muted">Step 2 of 5</span>` : "<span></span>"}<div class="right"><button class="btn filled" type="button" id="rc-next" disabled>Continue</button></div>`;
  app().innerHTML = inSetup ? setupFrame(2, "Save your recovery codes", body, actions)
    : onboardCard("rc-form", `<h2 style="margin:0 0 8px;font-size:24px;font-weight:400">Save your recovery codes</h2>${body}`, actions);
  wireRecovery(app(), codes);
  $("#rc-ok").onchange = (e) => { $("#rc-next").disabled = !e.target.checked; };
  $("#rc-next").onclick = () => afterSignIn();
}

// ---- guided setup -----------------------------------------------------------

function setupFrame(step, title, body, actions) {
  return `
  <div class="onboard"><div class="card">
    <div class="brand"><img src="icon.svg" alt="">HassFleet</div>
    <div class="card-content">
      <div class="stepper" aria-label="Step ${step} of 5">${[1, 2, 3, 4, 5].map((n) => `<span class="${n <= step ? "on" : ""}"></span>`).join("")}</div>
      <h2 style="margin:0 0 8px;font-size:24px;font-weight:400">${title}</h2>
      ${body}
    </div>
    <div class="card-actions">${actions}</div>
  </div></div>`;
}

function renderSetup(step, error = "") {
  if (step === 1) {
    app().innerHTML = setupFrame(1, "Welcome to HassFleet",
      `<p class="muted">HassFleet shows every Home Assistant you look after on one screen: updates, Repairs and backups, with an Update button. This takes about two minutes.</p>
       <p style="margin:16px 0 12px;font-weight:500">First, create the admin account for this dashboard.</p>
       ${error ? `<p class="form-error">${esc(error)}</p>` : ""}
       <div class="field"><label for="sc">Setup code</label><input id="sc" autocomplete="off" spellcheck="false" placeholder="XXXX-XXXX-XXXX" style="text-transform:uppercase">
         <span class="hint">Shown in the HassFleet log: the app's <b>Log</b> tab in Home Assistant, or <span class="mono">docker logs hassfleet</span>. It proves you run this server.</span></div>
       <div class="field"><label for="su">Username</label><input id="su" autocomplete="username"></div>
       <div class="field"><label for="sp">Password</label><input id="sp" type="password" autocomplete="new-password"><span class="hint">At least 10 characters.</span></div>
       <div class="field"><label for="sp2">Repeat password</label><input id="sp2" type="password" autocomplete="new-password"></div>`,
      `<span class="muted">Step 1 of 5</span><div class="right"><button class="btn plain" id="s-restore">Restore a backup</button><button class="btn filled" id="s-next">Create account</button></div>`);
    $("#sc").focus();
    $("#s-restore").onclick = () => renderRestore($("#sc").value.trim());
    $("#s-next").onclick = async () => {
      const c = $("#sc").value.trim(), u = $("#su").value.trim(), p = $("#sp").value, p2 = $("#sp2").value;
      if (p !== p2) return renderSetup(1, "The passwords do not match.");
      try {
        await api("POST", "/api/setup/admin", { setup_code: c, username: u, password: p });
        await loadMe();
        render();
      } catch (err) { renderSetup(1, err.message); }
    };
    return;
  }

  if (step === 3) {
    const port = S.me.control_port || "7443";
    const suggested = S.me.public_address || `${location.hostname}:${port}`;
    app().innerHTML = setupFrame(3, "Where can connectors reach HassFleet?",
      `<p class="muted">Each Home Assistant runs a small connector that connects <b>out</b> to HassFleet, so your instances need no port forwarding. Only HassFleet needs one reachable port: <b>TCP ${esc(port)}</b>.</p>
       <ul class="muted" style="padding-left:20px">
         <li>All instances on this network: use this machine's IP or name.</li>
         <li>Instances elsewhere: use a public name (or Tailscale name) and forward TCP ${esc(port)} to this machine.</li>
       </ul>
       ${error ? `<p class="form-error">${esc(error)}</p>` : ""}
       <div class="field"><label for="sa">Domain or IP address for connectors</label><input id="sa" value="${esc(suggested)}" placeholder="hassfleet.example.com or 192.168.1.20" spellcheck="false"><span class="hint">Port ${esc(port)} is added when you leave it out. You can also change this on the next step or in Settings.</span></div>
       <p class="form-warn" id="sa-warn" ${isLoopback(suggested) ? "" : "hidden"}>"localhost" only works for a connector on this same machine. Use this machine's IP address or a domain name.</p>
       <p class="muted" style="font-size:12px">Certificate fingerprint (connectors check this): <span class="mono">${esc(S.me.fingerprint || "")}</span></p>`,
      `<span class="muted">Step 3 of 5</span><div class="right"><button class="btn filled" id="s-next">Next</button></div>`);
    $("#sa").oninput = () => { $("#sa-warn").hidden = !isLoopback($("#sa").value); };
    $("#sa").select();
    $("#s-next").onclick = async () => {
      try {
        await api("POST", "/api/setup/address", { public_address: $("#sa").value });
        await loadMe();
        renderSetup(4);
      } catch (err) { renderSetup(3, err.message); }
    };
    return;
  }

  if (step === 4) {
    app().innerHTML = setupFrame(4, "Add your first instance", `<div id="wiz"></div>`,
      `<span class="muted">Step 4 of 5</span><div class="right" id="wiz-actions"></div>`);
    startWizard({
      mount: $("#wiz"), actions: $("#wiz-actions"), inSetup: true,
      onDone: () => renderSetup(5),
      onSkip: () => renderSetup(5, "", true),
    });
    return;
  }

  // step 5
  const skipped = arguments[2] === true;
  app().innerHTML = setupFrame(5, "You're all set",
    `<p class="muted">${skipped ? "You can add instances any time with <b>Add instance</b> on the Fleet page." : "HassFleet checks your instances every two minutes. Updates and Repairs show up on the Fleet page."}</p>
     <p class="muted">Tip: open HassFleet through your reverse proxy (for example Zoraxy) with HTTPS when you use it outside your home.</p>`,
    `<span class="muted">Step 5 of 5</span><div class="right"><button class="btn filled" id="s-next">Open dashboard</button></div>`);
  $("#s-next").onclick = async () => {
    await api("POST", "/api/setup/finish");
    await loadMe();
    await loadInstances();
    location.hash = "#/fleet";
    render();
  };
}

// renderRestore replaces the setup with a backup of another HassFleet.
function renderRestore(code = "") {
  app().innerHTML = `
  <div class="onboard"><form class="card" id="rs-form">
    <div class="brand"><img src="icon.svg" alt="">HassFleet</div>
    <div class="card-content">
      <h2 style="margin:0 0 8px;font-size:24px;font-weight:400">Restore a backup</h2>
      <p class="muted">This HassFleet takes over from the one the backup was made of: its instances, people, settings and keys. Switch the old one off first.</p>
      <p class="form-error" id="rs-err" hidden></p>
      <div class="field"><label for="rc">Setup code</label><input id="rc" autocomplete="off" spellcheck="false" placeholder="XXXX-XXXX-XXXX" style="text-transform:uppercase" value="${esc(code)}" required>
        <span class="hint">Shown in the HassFleet log: the app's <b>Log</b> tab in Home Assistant, or <span class="mono">docker logs hassfleet</span>.</span></div>
      <div class="field"><label for="rf">Backup file</label><input id="rf" type="file" accept=".hfbackup" required><span class="hint">Downloaded under Settings › Backups; its name ends in <span class="mono">.hfbackup</span>.</span></div>
      <div class="field"><label for="rp">Password of the backup</label><input id="rp" type="password" autocomplete="off" required></div>
    </div>
    <div class="card-actions"><button class="btn plain" type="button" id="rs-back">Back</button><div class="right"><button class="btn filled" type="submit" id="rs-ok">Restore</button></div></div>
  </form></div>`;
  $(code ? "#rf" : "#rc").focus();
  $("#rs-back").onclick = () => renderSetup(1);
  $("#rs-form").onsubmit = async (e) => {
    e.preventDefault();
    const btn = $("#rs-ok"), error = $("#rs-err");
    btn.disabled = true;
    error.hidden = true;
    try {
      const res = await fetch("/api/setup/restore", {
        method: "POST", credentials: "same-origin",
        headers: { "X-HassFleet": "1", "X-Setup-Code": $("#rc").value.trim(), "Content-Type": "application/json" },
        body: JSON.stringify({ password: $("#rp").value, file: await fileBase64($("#rf").files[0]) }),
      });
      const out = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(sentence(out.error || `Request failed (${res.status})`));
      renderRestored(out);
    } catch (err) {
      error.textContent = err.message;
      error.hidden = false;
      btn.disabled = false;
    }
  };
}

function fileBase64(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(r.result.slice(r.result.indexOf(",") + 1));
    r.onerror = () => reject(new Error("The file could not be read."));
    r.readAsDataURL(file);
  });
}

function renderRestored(out) {
  const n = (count, one, many) => `${count} ${count === 1 ? one : many}`;
  app().innerHTML = `
  <div class="onboard"><div class="card">
    <div class="brand"><img src="icon.svg" alt="">HassFleet</div>
    <div class="card-content">
      <h2 style="margin:0 0 8px;font-size:24px;font-weight:400">Restored</h2>
      <p class="muted">${n(out.instances, "instance", "instances")}, ${n(out.people, "account", "accounts")} and your settings are back, as they were on ${esc(new Date(out.created).toLocaleString([], { dateStyle: "medium", timeStyle: "short" }))}. Log in with your own account from before.</p>
      ${out.connectors ? `<p class="muted">${out.connectors === 1 ? "The connector connects by itself" : "The connectors connect by themselves"} when <span class="mono">${esc(out.public_address)}</span> leads to this machine. If the address changed, point its name or port forwarding here.</p>` : ""}
    </div>
    <div class="card-actions"><div class="right"><button class="btn filled" id="rs-login">Log in</button></div></div>
  </div></div>`;
  $("#rs-login").onclick = async () => { await loadMe(); render(); };
}

// ---- add instance wizard (always guided) --------------------------------------

let wizardTimer = null;
function stopWizardTimer() { if (wizardTimer) { clearInterval(wizardTimer); wizardTimer = null; } }

/**
 * Renders the guided "add instance" flow into opts.mount, with its buttons in
 * opts.actions. Used both inside setup and inside a dialog.
 * opts.reconnect = instance: skip naming and issue a new connection key.
 */
function startWizard(opts) {
  const W = { step: "type", name: "", mode: "app", id: null, key: "", error: "", startedAt: Date.now(), inst: null,
    group: isAdmin() ? "" : ((S.groups.find((g) => g.access === "manage") || {}).id || "") };
  stopWizardTimer();

  const set = (html, actions) => { opts.mount.innerHTML = html; opts.actions.innerHTML = actions; };

  async function cancel() {
    stopWizardTimer();
    // A key that was never used is cleaned up so it cannot be used later.
    if (W.id && !opts.reconnect) {
      const inst = await api("GET", `/api/instances/${W.id}`).catch(() => null);
      if (inst && !inst.enrolled) await api("DELETE", `/api/instances/${W.id}`).catch(() => {});
    }
    opts.onCancel && opts.onCancel();
  }

  function typeStep() {
    const choice = (v, title, tag, text, icon) => `
      <label class="choice"><input type="radio" name="mode" value="${v}" ${W.mode === v ? "checked" : ""}>
        <div><div class="t1">${title}${tag ? `<span class="tag">${tag}</span>` : ""}</div><div class="t2">${text}</div></div></label>`;
    set(`
      ${W.error ? `<p class="form-error">${esc(W.error)}</p>` : ""}
      <div class="field"><label for="wn">Name</label><input id="wn" maxlength="60" placeholder="e.g. Home, Parents, Holiday house" value="${esc(W.name)}"></div>
      ${!opts.reconnect && (S.groups.length || !isAdmin()) ? `<div class="field"><label for="wg">Group</label><select id="wg" class="select">
        ${isAdmin() ? `<option value="">No group</option>` : ""}${S.groups.filter((g) => isAdmin() || g.access === "manage").map((g) => `<option value="${esc(g.id)}" ${W.group === g.id ? "selected" : ""}>${esc(g.name)}</option>`).join("")}</select></div>` : ""}
      <p style="margin:0 0 8px;font-weight:500">How does HassFleet reach this instance?</p>
      <div class="choices">
        ${choice("app", "Home Assistant app", "Recommended", "For Home Assistant OS and Supervised. Install the HassFleet Connector app; no token needed, no port forwarding.")}
        ${choice("docker", "Docker container", "", "For Home Assistant Container. Run the connector next to it with a long-lived access token.")}
        ${choice("direct", "Direct connection", "", "No connector. HassFleet connects to a URL you give (local or Nabu Casa) with a long-lived token. The URL must be reachable from here.")}
      </div>`,
      `${opts.inSetup ? `<button class="btn plain" data-w="skip">Skip for now</button>` : `<button class="btn plain" data-w="cancel">Cancel</button>`}
       <button class="btn filled" data-w="next">Next</button>`);
    $("#wn", opts.mount).focus();
  }

  function waitingRow() {
    if (W.inst && W.inst.online && W.inst.status) {
      return `<div class="waiting ok">${ic("ok")}<div><b>${esc(W.name)} is connected.</b> <span class="muted">Home Assistant ${esc(W.inst.status.version)}</span></div></div>`;
    }
    if (W.inst && W.inst.online) {
      return `<div class="waiting"><div class="spinner"></div><div>Connected. Reading the first status…</div></div>`;
    }
    return `<div class="waiting"><div class="spinner"></div><div>Waiting for <b>${esc(W.name)}</b> to connect… <span class="muted">This updates by itself.</span></div></div>`;
  }

  function addressRow() {
    const addr = (S.me && S.me.public_address) || "";
    if (W.editAddr) {
      return `<div class="addr-row editing">
        <div class="field" style="flex:1;margin:0"><label for="wa">Domain or IP address for connectors</label><input id="wa" value="${esc(addr)}" placeholder="hassfleet.example.com:7443" spellcheck="false">
        <span class="hint">Instances elsewhere need a public name with TCP ${esc((S.me && S.me.control_port) || "7443")} forwarded to this machine. Saving makes a new key.</span></div>
        <div class="addr-btns"><button class="btn plain" data-w="addr-cancel">Cancel</button><button class="btn filled" data-w="addr-save">Save</button></div>
      </div>${W.addrError ? `<p class="form-error">${esc(W.addrError)}</p>` : ""}`;
    }
    return `<div class="addr-row"><div style="flex:1">The connector connects to <span class="mono"><b>${esc(addr)}</b></span>
      ${isLoopback(addr) ? `<div class="form-warn" style="margin:4px 0 0">"localhost" only works for a connector on this same machine.</div>` : ""}</div>
      <button class="btn plain" data-w="addr-edit">Change</button></div>`;
  }

  function connectStep() {
    const keyBox = `<div class="copybox"><span class="mono" id="wkey">${esc(W.key)}</span><button class="icon-btn sm" data-w="copy" aria-label="Copy connection key">${ic("copy", "s")}</button></div>`;
    let steps;
    if (W.mode === "app") {
      steps = `
      <ol class="steps">
        <li><div>Add the HassFleet app repository to that Home Assistant.
          <div style="margin-top:8px;display:flex;flex-wrap:wrap;gap:8px"><a class="btn outlined" href="${ADD_REPO_LINK}" target="_blank" rel="noopener">${ic("open", "xs")}Add to my Home Assistant</a></div>
          <div class="muted" style="margin-top:6px;font-size:12px">Or by hand: Settings › Apps › App store › ⋮ › Repositories, add <span class="mono">${esc(REPO_URL)}</span></div></div></li>
        <li><div>Install <b>HassFleet Connector</b> from the app store.</div></li>
        <li><div>Open the app's <b>Configuration</b> tab, paste this connection key, save, and start the app.${keyBox}
          <div class="muted" style="margin-top:6px;font-size:12px">The key works once and expires in 7 days.</div></div></li>
      </ol>`;
    } else {
      const compose = `services:
  hassfleet-connector:
    image: ghcr.io/blamethedns/hassfleet-connector:latest
    restart: unless-stopped
    environment:
      HASSFLEET_KEY: "${W.key}"
      HA_URL: "http://192.168.1.10:8123"
      HA_TOKEN: "paste-your-long-lived-token"
    volumes:
      - ./hassfleet-connector:/data`;
      steps = `
      <ol class="steps">
        <li><div>In that Home Assistant, open your profile › <b>Security</b> › <b>Long-lived access tokens</b> and create a token (the user must be an administrator).</div></li>
        <li><div>Add this service to a Compose file on the same machine, fill in <b>HA_URL</b> and <b>HA_TOKEN</b>, and run <span class="mono">docker compose up -d</span>.
          <div class="copybox"><span class="mono" id="wcompose">${esc(compose)}</span><button class="icon-btn sm" data-w="copy-compose" aria-label="Copy Compose file">${ic("copy", "s")}</button></div></div></li>
      </ol>`;
    }
    const done = W.inst && W.inst.online && W.inst.status;
    set(`${opts.reconnect ? `<p class="muted" style="margin-top:0">A new key for <b>${esc(W.name)}</b>. The current connection keeps working until the connector uses this key.</p>` : ""}
      ${addressRow()}${steps}<div id="wwait">${waitingRow()}</div>`,
      `<button class="btn plain" data-w="cancel">${opts.inSetup ? "Back" : "Cancel"}</button>
       <button class="btn filled" data-w="finish" ${done ? "" : "disabled"}>Continue</button>`);
  }

  function directStep() {
    set(`
      ${W.error ? `<p class="form-error">${esc(W.error)}</p>` : ""}
      <ol class="steps">
        <li><div>In that Home Assistant, open your profile › <b>Security</b> › <b>Long-lived access tokens</b> and create a token. Use an administrator account, otherwise Repairs stay empty.</div></li>
        <li><div>Enter the address HassFleet can reach and paste the token.</div></li>
      </ol>
      <div class="field"><label for="wu">Home Assistant URL</label><input id="wu" placeholder="http://192.168.1.10:8123 or https://….ui.nabu.casa" value="${esc(W.url || "")}"></div>
      <div class="field"><label for="wt">Long-lived access token</label><textarea id="wt" spellcheck="false"></textarea><span class="hint">Stored encrypted. You can revoke it in Home Assistant at any time.</span></div>
      <div id="wwait"></div>`,
      `<button class="btn plain" data-w="back">Back</button><button class="btn filled" data-w="connect">Connect</button>`);
    $("#wu", opts.mount).focus();
  }

  function doneStep() {
    stopWizardTimer();
    const st = W.inst.status || {};
    const ups = (st.updates || []).length, reps = (st.issues || []).length;
    set(`
      <div class="waiting ok">${ic("ok")}<div><b>${esc(W.name)} is connected.</b></div></div>
      <div class="summary">
        <div><span>Version</span>${esc(st.version || "–")}</div>
        <div><span>Installation</span>${esc(st.install_type || "–")}</div>
        <div><span>Updates</span>${ups ? `${ups} available` : "Up to date"}</div>
        <div><span>Repairs</span>${reps || "None"}</div>
      </div>`,
      `<span></span><button class="btn filled" data-w="close">${opts.inSetup ? "Next" : "Finish"}</button>`);
  }

  function poll() {
    stopWizardTimer();
    const tick = async () => {
      try {
        const inst = await api("GET", `/api/instances/${W.id}`);
        // For a new key on an existing instance, wait for a fresh connection.
        if (opts.reconnect && inst.since && new Date(inst.since).getTime() < W.startedAt) inst.online = false;
        W.inst = inst;
        const box = $("#wwait", opts.mount);
        if (box) box.innerHTML = waitingRow();
        const fin = $("[data-w=finish]", opts.actions);
        if (fin) fin.disabled = !(inst.online && inst.status);
        if (W.mode === "direct" && (inst.status || inst.last_error)) {
          if (inst.status) doneStep();
          else if (box) box.innerHTML = `<p class="form-error">${esc(inst.last_error)}</p>`;
        }
      } catch (_) { /* keep waiting */ }
    };
    tick();
    wizardTimer = setInterval(tick, 2000);
  }

  async function onAction(a) {
    if (a === "cancel") return W.step === "connect" && opts.inSetup && !opts.reconnect ? (await cancelToType()) : cancel();
    if (a === "skip") { stopWizardTimer(); return opts.onSkip && opts.onSkip(); }
    if (a === "copy") return copyText(W.key, $("#wkey", opts.mount));
    if (a === "copy-compose") return copyText($("#wcompose", opts.mount).textContent, $("#wcompose", opts.mount));
    if (a === "addr-edit") { W.editAddr = true; W.addrError = ""; connectStep(); const i = $("#wa", opts.mount); i.focus(); i.select(); return; }
    if (a === "addr-cancel") { W.editAddr = false; W.addrError = ""; return connectStep(); }
    if (a === "addr-save") {
      const value = $("#wa", opts.mount).value;
      try {
        await api("POST", "/api/setup/address", { public_address: value });
        await loadMe();
        const r = await api("POST", `/api/instances/${W.id}/key`);
        W.key = r.connection_key; W.editAddr = false; W.addrError = "";
        connectStep();
        toast("Address saved. Use the new key below.");
      } catch (err) { W.addrError = err.message; connectStep(); }
      return;
    }
    if (a === "back") { W.step = "type"; W.error = ""; return typeStep(); }
    if (a === "close") { stopWizardTimer(); return opts.onDone && opts.onDone(W.id); }
    if (a === "finish") return doneStep();
    if (a === "next") {
      W.name = $("#wn", opts.mount).value.trim();
      if ($("#wg", opts.mount)) W.group = $("#wg", opts.mount).value;
      W.mode = (opts.mount.querySelector("input[name=mode]:checked") || {}).value || "app";
      if (!W.name) { W.error = "Give the instance a name."; return typeStep(); }
      W.error = "";
      if (W.mode === "direct") { W.step = "direct"; return directStep(); }
      try {
        const r = await api("POST", "/api/instances", { name: W.name, mode: W.mode, group: W.group });
        W.id = r.id; W.key = r.connection_key; W.step = "connect"; W.inst = null;
        connectStep(); poll();
      } catch (err) { W.error = err.message; typeStep(); }
      return;
    }
    if (a === "connect") {
      W.url = $("#wu", opts.mount).value.trim();
      const token = $("#wt", opts.mount).value.trim();
      const btn = $("[data-w=connect]", opts.actions);
      btn.disabled = true; btn.textContent = "Connecting…";
      try {
        const r = await api("POST", "/api/instances", { name: W.name, mode: "direct", url: W.url, token, group: W.group });
        W.id = r.id; W.error = "";
        $("#wwait", opts.mount).innerHTML = `<div class="waiting"><div class="spinner"></div><div>Connected. Reading the first status…</div></div>`;
        poll();
      } catch (err) { W.error = err.message; directStep(); }
    }
  }

  async function cancelToType() {
    stopWizardTimer();
    if (W.id) {
      const inst = await api("GET", `/api/instances/${W.id}`).catch(() => null);
      if (inst && !inst.enrolled) await api("DELETE", `/api/instances/${W.id}`).catch(() => {});
    }
    W.id = null; W.step = "type"; typeStep();
  }

  const handler = (e) => {
    const b = e.target.closest("[data-w]");
    if (b && (opts.mount.contains(b) || opts.actions.contains(b))) { e.preventDefault(); onAction(b.dataset.w); }
  };
  opts.mount.onclick = handler;
  opts.actions.onclick = handler;

  if (opts.reconnect) {
    const inst = opts.reconnect;
    W.name = inst.name; W.mode = inst.mode; W.id = inst.id;
    api("POST", `/api/instances/${inst.id}/key`).then((r) => {
      W.key = r.connection_key; W.step = "connect"; connectStep(); poll();
    }).catch((err) => set(`<p class="form-error">${esc(err.message)}</p>`, `<button class="btn plain" data-w="cancel">Close</button>`));
  } else {
    typeStep();
  }
}

// ---- dialogs and menus --------------------------------------------------------

function openDialog(title, bodyHtml, actionsHtml) {
  closeDialog();
  const scrim = document.createElement("div");
  scrim.className = "scrim";
  scrim.id = "dialog";
  scrim.innerHTML = `<div class="dialog" role="dialog" aria-modal="true" aria-labelledby="dlg-t">
    <div class="dh"><h2 id="dlg-t">${title}</h2><button class="icon-btn" data-close aria-label="Close">${ic("close")}</button></div>
    <div class="db" id="dlg-b">${bodyHtml}</div>
    <div class="da" id="dlg-a">${actionsHtml || ""}</div></div>`;
  document.body.appendChild(scrim);
  return { body: $("#dlg-b"), actions: $("#dlg-a"), close: closeDialog, el: scrim };
}
function closeDialog() { stopWizardTimer(); const d = $("#dialog"); if (d) d.remove(); }

function openAddWizard(reconnect) {
  const d = openDialog(reconnect ? `New connection key` : "Add instance", "", "");
  d.el.querySelector("[data-close]").onclick = () => { d.actions.querySelector("[data-w=cancel]")?.click() || closeDialog(); };
  startWizard({
    mount: d.body, actions: d.actions, reconnect,
    onCancel: () => { closeDialog(); refreshAll(); },
    onDone: (id) => { closeDialog(); S.selected = id; refreshAll(); },
  });
}

function confirmDialog(title, text, okLabel, danger) {
  return new Promise((resolve) => {
    const d = openDialog(esc(title), `<p>${text}</p>`,
      `<button class="btn plain" data-r="0">Cancel</button><button class="btn ${danger ? "danger" : "filled"}" data-r="1">${esc(okLabel)}</button>`);
    d.el.addEventListener("click", (e) => {
      const b = e.target.closest("[data-r],[data-close]");
      if (!b) return;
      closeDialog();
      resolve(b.dataset.r === "1");
    });
  });
}

function promptDialog(title, label, value) {
  return new Promise((resolve) => {
    const d = openDialog(esc(title), `<div class="field"><label for="pd">${esc(label)}</label><input id="pd" maxlength="60" value="${esc(value)}"></div>`,
      `<button class="btn plain" data-r="0">Cancel</button><button class="btn filled" data-r="1">Save</button>`);
    $("#pd").focus();
    d.el.addEventListener("click", (e) => {
      const b = e.target.closest("[data-r],[data-close]");
      if (!b) return;
      const v = $("#pd").value;
      closeDialog();
      resolve(b.dataset.r === "1" ? v : null);
    });
  });
}

function closeMenu() { document.querySelectorAll(".popmenu").forEach((m) => m.remove()); }
function openMenu(anchor, items) {
  closeMenu();
  const m = document.createElement("div");
  m.className = "popmenu";
  m.setAttribute("role", "menu");
  m.innerHTML = items.map((it, i) => `<button role="menuitem" data-i="${i}" class="${it.danger ? "danger" : ""}">${ic(it.icon)}${esc(it.label)}</button>`).join("");
  document.body.appendChild(m);
  const r = anchor.getBoundingClientRect();
  m.style.top = `${Math.min(r.bottom, window.innerHeight - m.offsetHeight - 8)}px`;
  m.style.left = `${Math.max(8, Math.min(r.right, window.innerWidth - 8) - m.offsetWidth)}px`;
  m.addEventListener("click", (e) => {
    const b = e.target.closest("[data-i]");
    if (b) { closeMenu(); items[+b.dataset.i].run(); }
  });
  setTimeout(() => document.addEventListener("click", closeMenu, { once: true }), 0);
}

// ---- shell ------------------------------------------------------------------------

function counts() {
  let updates = 0, repairs = 0, backups = 0, offline = 0;
  for (const i of S.instances) {
    if (i.status) { updates += i.status.updates.length; repairs += problems(i); }
    if (i.backup_overdue) backups++;
    if (!i.online) offline++;
  }
  return { updates, repairs, backups, offline };
}

const TITLES = { fleet: "Fleet", updates: "Updates", repairs: "Repairs", activity: "Activity", settings: "Settings" };

function navHtml() {
  const r = route() === "instance" ? "fleet" : route(), c = counts();
  const nav = (id, icon, label, badge) => `<a href="#/${id}" class="${r === id ? "sel" : ""}">${ic(icon)}<span class="lbl">${label}</span>${badge ? `<span class="badge">${badge}</span>` : ""}</a>`;
  return `${nav("fleet", "fleet", "Fleet", c.offline ? `${c.offline} offline` : "")}
        ${nav("updates", "update", "Updates", c.updates)}
        ${nav("repairs", "wrench", "Repairs", c.repairs)}
        ${nav("activity", "history", "Activity")}`;
}

function renderShell() {
  const r = route();
  app().innerHTML = `
  <div class="shell ${S.navOpen ? "open" : ""}">
    <aside class="sidebar">
      <div class="menu"><button class="icon-btn" data-a="nav" aria-label="Toggle menu">${ic("menu")}</button><span class="title">HassFleet</span></div>
      <nav class="nav" id="nav-main" aria-label="Main">${navHtml()}</nav>
      <div class="foot nav">
        <a href="#/settings" class="${r === "settings" ? "sel" : ""}">${ic("cog")}<span class="lbl">Settings</span></a>
        <a href="#" data-a="logout">${ic("logout")}<span class="lbl">Log out</span></a>
      </div>
    </aside>
    <div class="main">
      <header class="topbar">
        <button class="icon-btn menu-btn" data-a="nav" aria-label="Open menu">${ic("menu")}</button>
        ${r === "instance" ? `<a class="icon-btn back" href="#/fleet" aria-label="Back to Fleet" title="Back to Fleet">${ic("back")}</a>` : ""}
        ${r === "settings" && S.settingsTab ? `<a class="icon-btn back" href="#/settings" aria-label="Back to Settings" title="Back to Settings">${ic("back")}</a>` : ""}
        <h1>${r === "instance" ? esc((S.instances.find((x) => x.id === S.detailId) || {}).name || "Instance") : r === "settings" ? settingsTitle() : TITLES[r]}</h1>
        ${r === "fleet" && S.instances.some((i) => can(i, "update")) ? `<button class="icon-btn" data-a="backup-many" aria-label="Back up instances" title="Back up instances">${ic("backup")}</button><button class="icon-btn" data-a="restart-many" aria-label="Restart instances" title="Restart instances">${ic("restart")}</button>` : ""}
        ${["fleet", "updates", "repairs"].includes(r) && S.instances.some((i) => can(i, "update")) ? `<button class="icon-btn" data-a="check-all" aria-label="Check all instances now" title="Check all instances now">${ic("refresh")}</button>` : ""}
        <button class="icon-btn" data-a="theme" aria-label="Theme: ${THEME_LABEL[getTheme()]} (click to change)" title="Theme: ${THEME_LABEL[getTheme()]} (click to change)">${ic(THEME_ICON[getTheme()])}</button>
      </header>
      <div id="page"></div>
    </div>
  </div>`;
  renderPage();
}

function renderPage() {
  const page = $("#page");
  if (!page) return;
  const r = route();
  if (r === "fleet") page.innerHTML = fleetPage();
  else if (r === "updates") page.innerHTML = updatesPage();
  else if (r === "repairs") page.innerHTML = repairsPage();
  else if (r === "activity") page.innerHTML = activityPage();
  else if (r === "settings") page.innerHTML = settingsPage();
  else if (r === "instance") { page.innerHTML = instancePage(); drawTrends(); }
  const s = $("#fleet-search");
  if (s && document.activeElement !== s) { s.value = S.filter; }
}

// ---- fleet page ---------------------------------------------------------------------

function statusCell(i) {
  if (i.mode !== "direct" && !i.enrolled) return `<span class="st warn">${ic("alert", "s")}Waiting for connector</span>`;
  if (i.restarting) return `<span class="st warn">${ic("autorenew", "s")}${i.restarting.queued ? "Waiting to restart" : "Restarting"}</span>`;
  if (i.backing_up && i.online) return `<span class="st warn">${ic("backup", "s")}${i.backing_up.queued ? "Waiting to back up" : "Backing up"}</span>`;
  if (!i.online) return `<span class="st bad">${ic("offline", "s")}Offline</span>`;
  if (i.last_error) return `<span class="st err">${ic("alert", "s")}Error</span>`;
  if (i.updating) return `<span class="st warn">${ic("update", "s")}Updating</span>`;
  return `<span class="st ok">${ic("ok", "s")}Online</span>`;
}

function subline(i) {
  const st = i.status;
  if (!st) return MODE_LABEL[i.mode] || "";
  const t = st.install_type === "Home Assistant OS" ? "Home Assistant OS" : `Home Assistant ${st.install_type}`;
  return st.machine ? `${t} · ${st.machine}` : t;
}

function fleetPage() {
  const f = S.filter.toLowerCase();
  const list = S.instances.filter((i) => !f || i.name.toLowerCase().includes(f));
  if (!S.instances.length) {
    if (!canAdd()) return `<div class="content narrow"><div class="card"><h2>No instances yet</h2>
      <div class="card-content"><p class="muted">No Home Assistant has been shared with you yet. Ask an admin to give you access.</p></div></div></div>`;
    return `<div class="content narrow"><div class="card"><h2>No instances yet</h2>
      <div class="card-content"><p class="muted">Add your first Home Assistant. A short guide walks you through it.</p></div>
      <div class="card-actions"><span></span><div class="right"><button class="btn filled" data-a="add">${ic("plus", "xs")}Add instance</button></div></div></div></div>`;
  }
  // With groups, rows are listed per group; instances without one come last.
  const grouped = S.groups.length > 0;
  if (grouped) list.sort((a, b) => (groupName(a.group) || "\uffff").localeCompare(groupName(b.group) || "\uffff"));
  let lastGroup = null;
  const rows = list.map((i) => {
    let head = "";
    if (grouped && i.group !== lastGroup) {
      lastGroup = i.group;
      const n = list.filter((x) => x.group === i.group).length;
      head = `<tr class="grp"><th colspan="9" scope="rowgroup">${ic(i.group ? "folder" : "fleet", "s")}${esc(groupName(i.group) || "No group")} <span class="muted">${n}</span></th></tr>`;
    }
    return head + rowHtml(i);
  }).join("");
  return fleetLayout(rows);
}

function rowHtml(i) {
  {
    const st = i.status;
    const ups = st ? st.updates.length : null, reps = st ? problems(i) : null;
    let backup = "–";
    if (st && st.backup.available) backup = st.backup.last_backup ? ago(st.backup.last_backup) : "None";
    else if (st) backup = "Not available";
    return `<tr class="${i.id === S.selected ? "sel" : ""}" data-a="select" data-id="${esc(i.id)}" title="Double-click for details">
      <th scope="row"><div>${esc(i.name)}</div><div class="cell-2">${esc(subline(i))}</div></th>
      <td>${statusCell(i)}</td>
      <td>${st ? esc(st.version) : "–"}</td>
      <td>${ups === null ? `<span class="muted">Unknown</span>` : ups ? `<span class="link-strong">${ups} available</span>` : `<span class="muted">Up to date</span>`}</td>
      <td>${reps === null ? `<span class="muted">–</span>` : reps ? `<span class="st err">${ic("alert", "s")}${reps}</span>` : `<span class="muted">0</span>`}</td>
      <td class="nw">${healthCell(i)}</td>
      <td class="${i.backup_overdue ? "err-text" : ""}">${esc(backup)}</td>
      <td class="muted">${esc(MODE_LABEL[i.mode] || i.mode)}${!i.online && i.last_ok ? ` · seen ${esc(ago(i.last_ok))}` : ""}</td>
      <td><button class="icon-btn sm" data-a="row-menu" data-id="${esc(i.id)}" aria-label="Actions for ${esc(i.name)}">${ic("dots")}</button></td>
    </tr>`;
  }
}

function fleetLayout(rows) {
  const sel = S.instances.find((i) => i.id === S.selected);
  return `
    <div class="toolbar">
      <label class="search">${ic("magnify", "s")}<input id="fleet-search" type="search" placeholder="Search ${S.instances.length} instance${S.instances.length === 1 ? "" : "s"}" aria-label="Search instances"></label>
      ${canAdd() ? `<button class="btn filled" data-a="add">${ic("plus", "xs")}Add instance</button>` : ""}
    </div>
    <div class="table-wrap"><table class="dt">
      <thead><tr>
        <th scope="col" style="width:17%">Instance</th><th scope="col" style="width:11%">Status</th>
        <th scope="col" style="width:9%">Version</th><th scope="col" style="width:11%">Updates</th>
        <th scope="col" style="width:7%">Repairs</th><th scope="col" style="width:18%">Health</th><th scope="col" style="width:11%">Last backup</th>
        <th scope="col" style="width:11%">Connection</th><th scope="col" style="width:5%"><span hidden>Actions</span></th>
      </tr></thead>
      <tbody>${rows || `<tr><td colspan="9" class="muted">No instance matches "${esc(S.filter)}".</td></tr>`}</tbody>
    </table></div>
    ${sel ? `<div class="content" style="padding-top:24px">${detailCards(sel)}</div>` : ""}`;
}

function updatesCard(i, titlePrefix) {
  const st = i.status;
  const unpicked = S.pickedUpdates[i.id] || new Set();
  const title = `${titlePrefix ? esc(i.name) + " · " : ""}Updates`;
  if (!st) {
    return `<section class="card wide"><h2>${title}</h2><div class="empty">${i.online ? "Reading status…" : "Shown again when the instance is online."}</div></section>`;
  }
  if (!st.updates.length) {
    return `<section class="card wide"><h2>${title}</h2><div class="li short"><span class="avatar-ic blue">${ic("ok")}</span><div class="txt"><div class="t1">Everything is up to date</div><div class="t2">Checked ${esc(ago(st.checked_at))}</div></div></div></section>`;
  }
  const iconFor = { core: "chip", os: "fleet", supervisor: "fleet", app: "pkg", other: "puzzle" };
  const kindLabel = { core: "Core", os: "Operating system", supervisor: "Supervisor", app: "App", other: "Integration or device" };
  const notes = (u) => (u.release_url && /^https:\/\//.test(u.release_url) ? ` · <a href="${esc(u.release_url)}" target="_blank" rel="noopener">release notes</a>` : "");
  const here = st.updates.filter((u) => u.can_install), there = st.updates.filter((u) => !u.can_install);
  const items = here.map((u) => `
    <label class="li">
      <input type="checkbox" data-a="pick" data-id="${esc(i.id)}" data-e="${esc(u.entity_id)}" ${unpicked.has(u.entity_id) ? "" : "checked"} ${u.in_progress ? "disabled" : ""} aria-label="Select ${esc(u.title)}">
      <span class="avatar-ic ${u.kind === "core" || u.kind === "os" ? "blue" : ""}">${ic(iconFor[u.kind] || "puzzle")}</span>
      <div class="txt"><div class="t1">${esc(u.title)} ${esc(u.latest)}</div>
        <div class="t2">${esc(kindLabel[u.kind] || "")} · installed ${esc(u.installed || "?")}${u.kind === "os" ? " · reboots" : ""}${u.in_progress ? " · <b>installing…</b>" : ""}${notes(u)}</div></div>
    </label>`).join("");
  const n = here.filter((u) => !u.in_progress && !unpicked.has(u.entity_id)).length;
  const mayUpdate = can(i, "update");
  let block = "";
  if (there.length) {
    const devices = [];
    for (const u of there) if (u.device_url && /^https?:\/\//i.test(u.device_url) && !devices.some((d) => d.url === u.device_url)) devices.push({ url: u.device_url, name: u.device_name || "device" });
    block = `<div class="sechead">Install on the device itself (${there.length})</div>${there.map((u) => `
      <div class="li"><span class="avatar-ic">${ic(iconFor[u.kind] || "puzzle")}</span>
        <div class="txt"><div class="t1">${esc(u.title)} ${esc(u.latest)}</div>
          <div class="t2">installed ${esc(u.installed || "?")}${u.device_name ? ` · ${esc(u.device_name)}` : ""}${notes(u)}</div></div></div>`).join("")}
      <div class="card-actions"><span class="muted">${devices.length ? "" : "Home Assistant cannot install these. Install them on the device or service itself."}</span><div class="right">
        ${mayUpdate ? `<button class="btn plain" data-a="skip" data-id="${esc(i.id)}" ${i.online ? "" : "disabled"}>Skip ${there.length === 1 ? "this" : "these"}</button>` : ""}
        ${devices.slice(0, 3).map((d) => `<a class="btn plain" href="${esc(d.url)}" target="_blank" rel="noopener">${ic("open", "xs")}Open ${esc(d.name)}</a>`).join("")}
      </div></div>`;
  }
  let head = items;
  if (here.length && !mayUpdate) {
    head = items.replace(/<input type="checkbox"[^>]*>/g, "") + `<div class="card-actions"><span class="muted">You can see these updates but not install them. Ask an admin for update rights.</span></div>`;
  } else if (here.length) {
    head = items + `
    <div class="card-actions">
      <div class="switch-row"><button class="switch" role="switch" aria-checked="${S.backupFirst}" aria-label="Back up first" data-a="backup-toggle"></button><span>Back up first</span></div>
      <div class="right"><button class="btn filled" data-a="install" data-id="${esc(i.id)}" ${n && i.online && !i.updating ? "" : "disabled"}>${i.updating ? "Updating…" : `Update selected (${n})`}</button></div>
    </div>`;
  }
  return `<section class="card wide"><h2>${title}</h2>${head}${block}</section>`;
}

// problems counts open repairs plus integrations that failed to set up.
function problems(i) {
  const st = i.status;
  return st ? st.issues.length + (st.failed_entries || []).length : 0;
}

const ENTRY_STATE = { setup_retry: "Retrying setup", setup_error: "Setup failed", migration_error: "Migration failed", failed_unload: "Failed to unload" };

function repairsCard(i, titlePrefix) {
  const st = i.status;
  const title = `${titlePrefix ? esc(i.name) + " · " : ""}Repairs`;
  if (!st) return `<section class="card"><h2>${title}</h2><div class="empty">No data yet.</div></section>`;
  if (!problems(i)) return `<section class="card"><h2>${title}</h2><div class="li short"><span class="avatar-ic blue">${ic("ok")}</span><div class="txt"><div class="t1">No repairs</div></div></div></section>`;
  const logNote = (l) => (l && l.length ? ` · ${l.length} log line${l.length === 1 ? "" : "s"}` : "");
  const row = (kind, n, icon, t1, t2) => `
    <button type="button" class="li click" data-a="repair" data-id="${esc(i.id)}" data-k="${kind}" data-n="${n}" aria-haspopup="dialog">
      <span class="avatar-ic red">${ic(icon)}</span>
      <span class="txt"><span class="t1">${esc(t1)}</span><span class="t2">${t2}</span></span>
      <span class="chev">${ic("chevron")}</span></button>`;
  const failed = (st.failed_entries || []).map((e, n) => row("entry", n, "puzzle", `${e.title || e.domain} is not working`,
    `${esc(e.domain)} · ${esc(ENTRY_STATE[e.state] || e.state)}${logNote(e.logs)}`)).join("");
  const issues = st.issues.map((is, n) => row("issue", n, "alert", is.title, `${esc(is.domain)}${is.severity ? " · " + esc(is.severity) : ""}${logNote(is.logs)}`)).join("");
  return `<section class="card"><h2>${title}</h2>${failed}${issues}
    <div class="card-actions"><span class="muted">Tap a repair to see what Home Assistant logged.</span></div></section>`;
}

// repairDialog shows one repair: what is wrong, the warnings and errors Home
// Assistant logged for the integration, and links to fix it there.
function repairDialog(i, kind, n) {
  const st = i.status;
  if (!st) return;
  const p = kind === "entry" ? (st.failed_entries || [])[n] : st.issues[n];
  if (!p) return;
  const isEntry = kind === "entry";
  const title = isEntry ? `${p.title || p.domain} is not working` : p.title;
  const sub = isEntry ? `${p.domain} · ${ENTRY_STATE[p.state] || p.state}` : `${p.domain}${p.severity ? " · " + p.severity : ""}`;
  const text = isEntry ? p.reason || "" : p.description || "";
  const logs = p.logs || [];
  const base = haURL(i);
  const fixURL = base ? base + (isEntry ? `/config/integrations/integration/${encodeURIComponent(p.domain)}` : "/config/repairs") : "";
  const logsURL = base ? `${base}/config/logs?filter=${encodeURIComponent(p.domain)}` : "";
  const when = (l) => `${esc(ago(l.time))}${l.count > 1 ? ` · ${l.count}×` : ""}`;
  let logHtml;
  if (logs.length) {
    logHtml = `<div class="logs">${logs.map((l) => `
      <div class="log"><div class="lh"><span class="lvl ${/^warn/i.test(l.level) ? "w" : ""}">${esc(l.level)}</span>${when(l)}</div>
        <div class="msg">${esc(l.message)}</div>
        ${l.source ? `<div class="src">${esc(l.source)}</div>` : ""}
        ${l.exception ? `<details><summary>Traceback</summary><pre class="msg">${esc(l.exception)}</pre></details>` : ""}</div>`).join("")}</div>`;
  } else if (st.logs_read) {
    logHtml = `<p class="muted">Home Assistant logged no warnings or errors for ${esc(p.domain)} since it last started.</p>`;
  } else {
    logHtml = `<p class="muted">Update the HassFleet Connector on this instance to 0.7.0 to see the log lines here.</p>`;
  }
  const d = openDialog(esc(title), `
    <div class="t2 muted">${esc(sub)}</div>
    ${text ? `<p class="desc">${esc(text)}</p>` : ""}
    ${!isEntry && p.learn_more_url && /^https:\/\//.test(p.learn_more_url) ? `<p style="margin:4px 0 0"><a href="${esc(p.learn_more_url)}" target="_blank" rel="noopener">Learn more</a></p>` : ""}
    <div class="sub">Logged by Home Assistant</div>${logHtml}
    ${base ? "" : `<p class="muted">${can(i, "manage") ? `HassFleet does not know the address of this Home Assistant. <a href="#" data-r="addr">Set it</a> to open it from here.` : "HassFleet does not know the address of this Home Assistant."}</p>`}`,
    `<button class="btn plain left" data-r="copy">${ic("copy", "xs")}Copy</button>
     ${logsURL ? `<a class="btn plain" href="${esc(logsURL)}" target="_blank" rel="noopener">Logs</a>` : ""}
     ${fixURL ? `<a class="btn filled" href="${esc(fixURL)}" target="_blank" rel="noopener">${ic("open", "xs")}Open in Home Assistant</a>` : ""}`);
  d.el.addEventListener("click", (e) => {
    const b = e.target.closest("[data-r],[data-close]");
    if (!b) return;
    if (b.dataset.r === "copy") {
      const lines = [`${i.name}: ${title}`, sub, text].filter(Boolean);
      for (const l of logs) {
        lines.push("", `${l.level} ${new Date(l.time).toLocaleString()}${l.count > 1 ? ` (${l.count}×)` : ""} ${l.logger}${l.source ? ` (${l.source})` : ""}`, l.message);
        if (l.exception) lines.push(l.exception);
      }
      copyText(lines.join("\n"));
      return;
    }
    if (b.dataset.r === "addr") { e.preventDefault(); closeDialog(); addressDialog(i); return; }
    closeDialog();
  });
}

function infoCard(i) {
  const st = i.status;
  const row = (k, v) => `<div class="li short"><div class="txt"><div class="t2">${k}</div><div>${v}</div></div></div>`;
  let backup = "–";
  if (st && st.backup.available) backup = st.backup.last_backup ? `${esc(ago(st.backup.last_backup))} · ${st.backup.count} stored` : "No backups";
  else if (st) backup = "Not available on this installation";
  return `<section class="card"><h2>${esc(i.name)}</h2>
    ${row("Connection", `${esc(MODE_LABEL[i.mode] || i.mode)}${i.connector_version ? ` · connector ${esc(i.connector_version)}` : ""}${i.url ? ` · <span class="mono">${esc(i.url)}</span>` : ""}`)}
    ${row("Last checked", st ? esc(ago(st.checked_at)) : "Never")}
    ${row("Last backup", `<span class="${i.backup_overdue ? "err-text" : ""}">${backup}</span>`)}
    ${healthSummary(i) ? row("Health", healthCell(i)) : ""}
    ${i.last_error ? row("Problem", `<span class="err-text">${esc(i.last_error)}</span>`) : ""}
    ${st && st.warnings && st.warnings.length ? row("Note", esc(st.warnings.join(" "))) : ""}
    <div class="card-actions"><span></span><div class="right">
      ${can(i, "update") ? `<button class="btn plain" data-a="refresh" data-id="${esc(i.id)}">Check now</button>` : ""}
      ${can(i, "update") ? `<button class="btn plain" data-a="restart" data-id="${esc(i.id)}" ${canRestartNow(i) ? "" : "disabled"}>${ic("restart", "xs")}Restart…</button>` : ""}
      ${i.mode !== "direct" && can(i, "manage") ? `<button class="btn plain" data-a="rekey" data-id="${esc(i.id)}">New connection key</button>` : ""}
      ${haURL(i) ? `<a class="btn plain" href="${esc(haURL(i))}" target="_blank" rel="noopener">${ic("open", "xs")}Open Home Assistant</a>` : ""}
      <a class="btn plain" href="#/instance/${encodeURIComponent(i.id)}">Details</a>
    </div></div></section>`;
}

// ---- instance page -------------------------------------------------------------------

function gb(n) { return n >= 100 ? `${Math.round(n)} GB` : `${(+n).toFixed(1)} GB`; }

function instancePage() {
  const i = S.instances.find((x) => x.id === S.detailId);
  if (!i) return `<div class="content narrow"><div class="card"><div class="empty" style="padding-top:20px">This instance no longer exists. <a href="#/fleet">Back to Fleet</a></div></div></div>`;
  const st = i.status;
  const url = haURL(i);
  const ups = st ? st.updates.length : null, reps = st ? problems(i) : null;
  let backup = "–";
  if (st && st.backup.available) backup = st.backup.last_backup ? ago(st.backup.last_backup) : "None";
  else if (st) backup = "Not available";
  const fact = (k, v) => `<div class="fact"><span class="fk">${k}</span><div>${v}</div></div>`;
  const hero = `<section class="card">
    <div class="hero"><div class="hero-main"><div class="hero-name">${esc(i.name)}</div><div class="muted">${i.group ? `${ic("folder", "xs")}${esc(groupName(i.group))} · ` : ""}${esc(subline(i))}${i.access !== "manage" ? ` · you can ${i.access === "update" ? "view and update" : "view"}` : ""}</div></div>${statusCell(i)}</div>
    <div class="facts">
      ${fact("Version", st ? esc(st.version) : "–")}
      ${fact("Updates", ups === null ? "–" : ups ? `<span class="link-strong">${ups} available</span>` : "Up to date")}
      ${fact("Repairs", reps === null ? "–" : reps ? `<span class="err-text">${reps}</span>` : "None")}
      ${fact("Health", (() => { const h = healthSummary(i); return !h ? "–" : h.level === "ok" ? "Good" : `<span class="${h.level === "bad" ? "err-text" : "warn-text"}">${esc(h.text)}</span>`; })())}
      ${fact("Last backup", `<span class="${i.backup_overdue ? "err-text" : ""}">${esc(backup)}</span>`)}
    </div>
    <div class="card-actions"><span class="muted">${st ? `Checked ${esc(ago(st.checked_at))}` : "Not checked yet"}</span><div class="right">
      ${can(i, "update") ? `<button class="btn plain" data-a="refresh" data-id="${esc(i.id)}">Check now</button>` : ""}
      ${can(i, "update") ? `<button class="btn plain" data-a="restart" data-id="${esc(i.id)}" ${canRestartNow(i) ? "" : "disabled"}>${ic("restart", "xs")}Restart…</button>` : ""}
      ${can(i, "update") && st && st.backup.available ? `<button class="btn plain" data-a="backup" data-id="${esc(i.id)}" ${canBackupNow(i) ? "" : "disabled"}>${ic("backup", "xs")}Back up now…</button>` : ""}
      ${i.mode !== "direct" && can(i, "manage") ? `<button class="btn plain" data-a="rekey" data-id="${esc(i.id)}">New connection key</button>` : ""}
      ${url ? `<a class="btn filled" href="${esc(url)}" target="_blank" rel="noopener">${ic("open", "xs")}Open Home Assistant</a>` : canOpenThrough(i) ? `<button class="btn filled" data-a="open-through" data-id="${esc(i.id)}">${ic("open", "xs")}Open Home Assistant</button>` : ""}
    </div></div></section>`;
  return `<div class="content narrow">${restartBanner(i)}${backupBanner(i)}${hero}
    <div class="cards">${updatesCard(i)}${repairsCard(i)}</div>
    <div class="cards">${healthCard(i)}${backupsCard(i)}</div>
    ${i.status || i.online ? `<div class="cards">${trendsCard(i)}</div>` : ""}
    <div class="cards">${logCard(i)}</div>
    <div class="cards">${systemCard(i)}${connectionCard(i)}</div>
    <div class="cards">${openCard(i)}${instanceActivityCard(i)}</div></div>`;
}

// ---- trends -------------------------------------------------------------------------

const TREND_RANGES = [["7d", "7 days", 7], ["30d", "30 days", 30], ["1y", "1 year", 365]];
const DAY = 86400;
const DOWN_DAY = 300; // seconds offline before a day counts as one with an outage; a restart is shorter

function trendRange() {
  let r = null;
  try { r = localStorage.getItem("hf-trend"); } catch (_) { /* not saved */ }
  return TREND_RANGES.find((x) => x[0] === r) || TREND_RANGES[1];
}

async function loadHistory(id, poll = false) {
  const range = trendRange()[0], key = `${id} ${range}`, old = S.history;
  if (old && old.key === key && old.data && Date.now() - old.at < 60000) return;
  try { S.history = { key, at: Date.now(), data: await api("GET", `/api/instances/${encodeURIComponent(id)}/history?range=${range}`, undefined, poll) }; }
  catch (err) { if (!old || old.key !== key) S.history = { key, at: Date.now(), error: err.message }; }
}

const dayShort = (d) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
const dayLong = (d) => d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short", year: "numeric" });
const dayOf = (s) => new Date(s + "T12:00:00");
const aboutDays = (n) => n <= 1 ? "a day" : n < 14 ? `${n} days` : `${Math.floor((n + 3) / 7)} weeks`;
const onlinePct = (up, down) => up + down === 0 ? "–" : down === 0 ? "100%" : `${(Math.floor(up / (up + down) * 1000) / 10).toFixed(1)}%`;
function hoursText(sec) {
  const m = Math.max(1, Math.round(sec / 60));
  if (m < 60) return `${m} min`;
  if (m < 2880) return `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`;
  return `${Math.floor(m / 1440)} days`;
}
const barName = (b) => b.from === b.to ? dayLong(dayOf(b.from)) : `${dayShort(dayOf(b.from))} to ${dayShort(dayOf(b.to))}`;
const barState = (b) => b.up + b.down === 0 ? "none" : b.down >= DOWN_DAY ? "down" : "up";
const barText = (b) => b.up + b.down === 0 ? "Not measured" : b.down < 30 ? "Online" : `Offline ${hoursText(b.down)}`;

function trendsCard(i) {
  const range = trendRange();
  const h = S.history && S.history.key === `${i.id} ${range[0]}` ? S.history : null;
  const d = h && h.data;
  const seg = `<div class="seg" role="group" aria-label="Period">${TREND_RANGES.map(([k, l]) => `<button data-a="trend" data-range="${k}" aria-pressed="${k === range[0]}">${l}</button>`).join("")}</div>`;
  const card = (body, foot = "") => `<section class="card" id="trends"><div class="h2row"><h2>Trends</h2>${seg}</div>${body}${foot}</section>`;
  if (!d) return card(`<div class="empty">${h && h.error ? esc(h.error) : "Loading…"}</div>`);
  if (!d.since) return card(`<div class="empty">HassFleet measures from now on. The first numbers are here within a few minutes.</div>`);
  const last = (k) => { const p = d.points.filter((x) => x[k] != null); return p.length ? p[p.length - 1][k] : null; };
  const disk = last("disk"), mem = last("mem");
  const row = (name, val, plot) => `<div class="ct"><div class="ct-h"><b>${name}</b><span>${val}</span></div>${plot}</div>`;
  let body = "";
  if (S.trendTable) body = trendTable(d);
  else {
    const plot = (k, label) => `<div class="plot" data-plot="${k}" tabindex="0" role="img" aria-label="${esc(label)}"></div>`;
    if (disk !== null) {
      const f = d.forecast, pct = Math.round(disk);
      const soon = f ? `${f.limit === 100 ? "full" : `${f.limit}%`} in about ${aboutDays(f.days)}` : "";
      body += row("Disk", `${pct}%${soon ? ` · <span class="${f.days <= 14 ? "warn-text" : ""}">${soon}</span>` : ""}`, plot("disk", `Disk use over ${range[1]}, now ${pct}%${soon ? `, ${soon}` : ""}`));
    }
    if (mem !== null) {
      const lo = Math.round(d.mem_low), hi = Math.round(d.mem_high), pct = Math.round(mem);
      const usual = d.mem_low == null ? "" : lo === hi ? ` · usually ${lo}%` : ` · usually ${lo} to ${hi}%`;
      body += row("Memory", pct + "%" + usual, plot("mem", `Memory use over ${range[1]}, now ${pct}%${usual}`));
    }
    const kinds = new Set(d.online.map(barState));
    const per = range[2] > 31 ? "in a week" : "in a day";
    const legend = [["down", `Offline for 5 minutes or longer ${per}`], ["none", "Not measured"]].filter(([k]) => kinds.has(k)).map(([k, l]) => `<span><i class="b ${k}"></i>${l}</span>`).join("");
    const val = onlinePct(d.up, d.down) + (d.down >= 30 ? ` · offline ${hoursText(d.down)}` : "");
    body += row("Online", val, `<div class="plot bars" data-plot="online" tabindex="0" role="img" aria-label="${esc(`Online over ${range[1]}: ${val}`)}"></div>${legend ? `<div class="legend">${legend}</div>` : ""}`);
  }
  const notes = [];
  if (d.since > d.from + DAY) notes.push(`Measured since ${dayShort(new Date(d.since * 1000))}`);
  if (disk === null && mem === null) notes.push("disk and memory are only known on Home Assistant OS and Supervised");
  const note = notes.join("; ");
  return card(body, `<div class="card-actions"><span class="muted">${esc(note.charAt(0).toUpperCase() + note.slice(1))}</span><div class="right"><button class="btn plain" data-a="trend-table" aria-pressed="${!!S.trendTable}">${S.trendTable ? "Show charts" : "Show as table"}</button></div></div>`);
}

function trendTable(d) {
  const pad = (n) => String(n).padStart(2, "0");
  const iso = (t) => { const x = new Date(t * 1000); return `${x.getFullYear()}-${pad(x.getMonth() + 1)}-${pad(x.getDate())}`; };
  const has = (k) => d.points.some((p) => p[k] != null);
  const cols = [["disk", "Disk", (l) => l[l.length - 1]], ["mem", "Memory", (l) => l.reduce((a, b) => a + b, 0) / l.length]].filter(([k]) => has(k));
  const rows = d.online.filter((b) => b.up + b.down > 0 || d.points.some((p) => iso(p.t) >= b.from && iso(p.t) <= b.to)).reverse().map((b) => {
    const pts = d.points.filter((p) => iso(p.t) >= b.from && iso(p.t) <= b.to);
    return `<tr><td class="nw">${esc(barName(b))}</td>${cols.map(([k, , f]) => { const l = pts.map((p) => p[k]).filter((v) => v != null); return `<td>${l.length ? `${Math.round(f(l))}%` : "–"}</td>`; }).join("")}<td>${onlinePct(b.up, b.down)}</td><td class="${b.down >= DOWN_DAY ? "err-text" : ""}">${b.down >= 30 ? hoursText(b.down) : "–"}</td></tr>`;
  }).join("");
  return `<div class="trend-table"><table class="dt"><thead><tr><th>${d.online[0].from === d.online[0].to ? "Day" : "Week"}</th>${cols.map((c) => `<th>${c[1]}</th>`).join("")}<th>Online</th><th>Offline</th></tr></thead><tbody>${rows}</tbody></table></div>`;
}

// drawTrends fills the charts, at the width they have on the page.
function drawTrends() {
  const d = S.history && S.history.data;
  if (d) document.querySelectorAll(".plot[data-plot]").forEach((el) => el.dataset.plot === "online" ? drawBars(el, d) : drawLine(el, el.dataset.plot, d));
}

function drawBars(el, d) {
  el.innerHTML = d.online.map((b) => `<i class="b ${barState(b)}"></i>`).join("") + `<div class="tip" hidden></div>`;
  const w = el.clientWidth / d.online.length;
  el.hits = d.online.map((b, n) => ({ x: (n + .5) * w, html: `<b>${barText(b)}</b><span>${barName(b)}</span>` }));
}

function drawLine(el, key, d) {
  const range = trendRange()[2], W = el.clientWidth, H = key === "disk" ? 164 : 116;
  const L = 40, R = 12, T = 10, B = 24;
  const pts = d.points.filter((p) => p[key] != null).map((p) => ({ t: p.t, v: p[key] }));
  if (!pts.length || W < 80) return;
  const f = key === "disk" ? d.forecast : null;
  const end = d.to + (f ? Math.min(f.days, range * .3) * DAY : 0);
  const X = (t) => L + (Math.max(t, d.from) - d.from) / (end - d.from) * (W - L - R);
  const Y = (v) => T + (100 - Math.min(100, v)) / 100 * (H - T - B);
  const n = (v) => v.toFixed(1);
  // A longer time without measurements is a gap in the line.
  const gap = range > 31 ? 4 * DAY : range > 7 ? 1.5 * DAY : DAY / 4;
  let path = "";
  pts.forEach((p, k) => { path += `${k && p.t - pts[k - 1].t <= gap ? "L" : "M"}${n(X(p.t))},${n(Y(p.v))}${pts[k + 1] && pts[k + 1].t - p.t <= gap ? "" : "h.01"}`; });
  const grid = [0, 50, 100].map((v) => `<line class="grid" x1="${L}" x2="${W - R}" y1="${n(Y(v))}" y2="${n(Y(v))}"/><text x="${L - 8}" y="${n(Y(v) + 4)}" text-anchor="end">${v}%</text>`).join("");
  let limit = "";
  if (key === "disk") {
    // The label is above the line, or below it where the disk is fuller.
    const y = Y(DISK_FULL), above = !pts.some((p) => X(p.t) < L + 90 && p.v > DISK_FULL - 2);
    limit = `<line class="limit" x1="${L}" x2="${W - R}" y1="${n(y)}" y2="${n(y)}"/><text class="limit-t" x="${L + 4}" y="${n(above ? y - 3 : y + 14)}">Alert at ${DISK_FULL}%</text>`;
  }
  const lastP = pts[pts.length - 1], now = d.to - lastP.t <= gap;
  let more = "";
  if (f && now) {
    const days = Math.min((end - lastP.t) / DAY, (f.limit - lastP.v) / f.slope);
    more = `<path class="fc" d="M${n(X(lastP.t))},${n(Y(lastP.v))}L${n(X(lastP.t + days * DAY))},${n(Y(lastP.v + days * f.slope))}"/>`;
  }
  const lab = (t) => dayShort(new Date(t * 1000));
  const mid = (d.from + d.to) / 2;
  el.innerHTML = `<svg width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" aria-hidden="true">${grid}${limit}
    <text x="${L}" y="${H - 5}">${lab(d.from)}</text><text x="${n(X(mid))}" y="${H - 5}" text-anchor="middle">${lab(mid)}</text><text x="${n(X(d.to))}" y="${H - 5}" text-anchor="${end > d.to + range * .05 * DAY ? "middle" : "end"}">Today</text>
    ${more}<path class="ln" d="${path}"/>${now ? `<circle class="dot" cx="${n(X(lastP.t))}" cy="${n(Y(lastP.v))}" r="4"/>` : ""}
    <g class="hv" hidden><line y1="${T}" y2="${H - B}"/><circle class="dot" r="5"/></g></svg><div class="tip" hidden></div>`;
  const when = (t) => { const x = new Date(t * 1000); return range > 31 ? dayLong(x) : `${dayLong(x)}, ${x.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}`; };
  el.hits = pts.map((p) => ({ x: X(p.t), y: Y(p.v), html: `<b>${p.v.toFixed(1)}%</b><span>${when(p.t)}</span>` }));
}

// showTip shows the value nearest to the pointer, or none for null.
function showTip(el, k) {
  const tip = $(".tip", el), hv = $(".hv", el), hit = k === null ? null : el.hits[k];
  el.hit = hit ? k : null;
  if (!tip) return;
  tip.hidden = !hit;
  el.classList.toggle("on", !!hit);
  el.querySelectorAll(".b").forEach((b, n) => b.classList.toggle("sel", n === el.hit));
  if (hv) hv.toggleAttribute("hidden", !hit);
  if (!hit) return;
  tip.innerHTML = hit.html;
  const w = tip.offsetWidth;
  tip.style.left = `${Math.max(0, Math.min(el.clientWidth - w, hit.x > el.clientWidth / 2 ? hit.x - w - 12 : hit.x + 12))}px`;
  if (hv) {
    $("line", hv).setAttribute("x1", hit.x); $("line", hv).setAttribute("x2", hit.x);
    $("circle", hv).setAttribute("cx", hit.x); $("circle", hv).setAttribute("cy", hit.y);
  }
}
const plotAt = (e) => e.target.closest ? e.target.closest(".plot") : null;
document.addEventListener("pointermove", (e) => {
  const el = plotAt(e);
  document.querySelectorAll(".plot.on").forEach((p) => { if (p !== el && p !== document.activeElement) showTip(p, null); });
  if (!el || !el.hits) return;
  const x = e.clientX - el.getBoundingClientRect().left;
  let best = 0;
  el.hits.forEach((h, k) => { if (Math.abs(h.x - x) < Math.abs(el.hits[best].x - x)) best = k; });
  showTip(el, best);
});
document.addEventListener("focusout", (e) => { const el = plotAt(e); if (el && el.hits) showTip(el, null); });
document.addEventListener("keydown", (e) => {
  const el = plotAt(e);
  if (!el || !el.hits) return;
  const top = el.hits.length - 1, cur = el.hit == null ? top + 1 : el.hit;
  const to = { ArrowLeft: Math.max(0, cur - 1), ArrowRight: Math.min(top, cur + 1), Home: 0, End: top, Escape: null }[e.key];
  if (to === undefined) return;
  e.preventDefault();
  showTip(el, to);
});
let resizeTimer = null;
window.addEventListener("resize", () => { clearTimeout(resizeTimer); resizeTimer = setTimeout(drawTrends, 100); });

function kvCard(title, rows, foot) {
  const body = rows.filter((r) => r && r[1] !== "" && r[1] != null).map(([k, v]) => `<div class="k">${k}</div><div>${v}</div>`).join("");
  return `<section class="card"><h2>${title}</h2>${body ? `<div class="kv">${body}</div>` : `<div class="empty">No data yet.</div>`}${foot || ""}</section>`;
}

function systemCard(i) {
  const st = i.status;
  if (!st) return kvCard("System", []);
  const h = st.host;
  const old = i.mode !== "direct" && !st.entities;
  return kvCard("System", [
    ["Home Assistant", esc(st.version)],
    ["Installation", esc(st.install_type)],
    ["Operating system", st.os_version ? `Home Assistant OS ${esc(st.os_version)}` : h && h.os ? esc(h.os) : ""],
    ["Supervisor", esc(st.supervisor_version || "")],
    ["Machine", esc(st.machine || "")],
    ["Host name", esc((h && h.hostname) || i.hostname || "")],
    ["Location", esc(st.location_name || "")],
    ["Time zone", esc(st.time_zone || "")],
    ["Integrations", st.integrations ? String(st.integrations) : ""],
    ["Entities", st.entities ? String(st.entities) : ""],
  ], old ? `<div class="card-actions"><span class="muted">Update the HassFleet Connector on this instance to see more details.</span></div>` : "");
}

function connectionCard(i) {
  const st = i.status || {};
  const link = (u) => (u && /^https?:\/\//i.test(u) ? `<a href="${esc(u)}" target="_blank" rel="noopener" class="mono">${esc(u)}</a>` : "");
  return kvCard("Connection", [
    ["Type", esc(MODE_LABEL[i.mode] || i.mode)],
    ["Connector", esc(i.connector_version || "")],
    ["Connected", i.online && i.since ? esc(ago(i.since)) : i.online ? "Yes" : `<span class="err-text">No</span>${i.last_ok ? ` · last seen ${esc(ago(i.last_ok))}` : ""}`],
    ["Connects from", esc((i.remote || "").replace(/:\d+$/, ""))],
    ["URL", link(i.url)],
    ["Address you set", link(i.open_url)],
    ["External URL", link(st.external_url)],
    ["Home Assistant Cloud", link(st.remote_url)],
    ["Internal URL", link(st.internal_url)],
    ["Local network", link(st.local_url)],
    ["Home Assistant user", !st.user ? "" : !st.not_admin ? `${esc(st.user)} · administrator` :
      `${esc(st.user)} · <span class="err-text">not an administrator</span>, so HassFleet cannot read the repairs and logs. ${
      i.mode === "direct" ? `Make this user an administrator in Home Assistant (Settings › People)${can(i, "manage") ? `, or <a href="#" data-a="token" data-id="${esc(i.id)}">replace the token</a>` : ""}.`
      : "Make this user an administrator in Home Assistant (Settings › People), or put an administrator's long-lived token in <span class=\"mono\">HA_TOKEN</span> and restart the connector."}`],
    ["Problem", i.last_error ? `<span class="err-text">${esc(i.last_error)}</span>` : ""],
    ["Note", st.warnings && st.warnings.length ? esc(st.warnings.join(" ")) : ""],
  ]);
}

function instanceActivityCard(i) {
  const list = S.events.filter((e) => e.instance_id ? e.instance_id === i.id : e.instance === i.name).slice(0, 15);
  return `<section class="card"><h2>Activity</h2>${list.length ? list.map((e) => `
    <div class="li short"><span class="avatar-ic ${e.level === "info" ? "blue" : "red"}">${ic(e.level === "info" ? "history" : "alert")}</span>
      <div class="txt"><div>${esc(e.text)}</div><div class="t2">${esc(new Date(e.at).toLocaleString())}${e.user ? ` · ${esc(e.user)}` : ""}</div></div></div>`).join("") : `<div class="empty">Nothing yet.</div>`}</section>`;
}

function detailCards(i) {
  return `<div class="cards">${updatesCard(i)}${repairsCard(i)}</div><div class="cards">${infoCard(i)}</div>`;
}

// ---- other pages ------------------------------------------------------------------------

function updatesPage() {
  const withUpdates = S.instances.filter((i) => i.status && i.status.updates.length);
  if (!withUpdates.length) return `<div class="content narrow"><div class="card"><div class="li short"><span class="avatar-ic blue">${ic("ok")}</span><div class="txt"><div class="t1">Everything is up to date</div><div class="t2">Across ${S.instances.length} instance${S.instances.length === 1 ? "" : "s"}</div></div></div></div></div>`;
  return `<div class="content narrow">${withUpdates.map((i) => `<div class="cards">${updatesCard(i, true)}</div>`).join("")}</div>`;
}

function repairsPage() {
  const withIssues = S.instances.filter((i) => i.status && problems(i));
  if (!withIssues.length) return `<div class="content narrow"><div class="card"><div class="li short"><span class="avatar-ic blue">${ic("ok")}</span><div class="txt"><div class="t1">No repairs</div><div class="t2">Nothing needs fixing right now</div></div></div></div></div>`;
  return `<div class="content narrow">${withIssues.map((i) => `<div class="cards">${repairsCard(i, true)}</div>`).join("")}</div>`;
}

function activityPage() {
  if (!S.events.length) return `<div class="content narrow"><div class="card"><div class="empty" style="padding-top:20px">Nothing has happened yet.</div></div></div>`;
  return `<div class="content narrow"><div class="card">${S.events.slice(0, 200).map((e) => `
    <div class="li short"><span class="avatar-ic ${e.level === "info" ? "blue" : "red"}">${ic(e.level === "info" ? "history" : "alert")}</span>
      <div class="txt"><div>${e.instance ? `<b>${esc(e.instance)}</b> · ` : ""}${esc(e.text)}</div><div class="t2">${esc(new Date(e.at).toLocaleString())}${e.user ? ` · ${esc(e.user)}` : ""}${e.ip ? ` · ${esc(e.ip)}` : ""}</div></div></div>`).join("")}</div></div>`;
}

// ---- settings ---------------------------------------------------------------------------

// Settings sections, like Home Assistant's Settings page.
const SETTINGS = [
  { id: "people", icon: "account", color: "blue", title: "People", text: "Invite people, groups and rights", admin: true },
  { id: "notifications", icon: "bell", color: "orange", title: "Notifications", text: "Alerts through Home Assistant or e-mail", admin: true },
  { id: "connectors", icon: "lan", color: "green", title: "Connectors", text: "Address connectors dial, checks, backup warning and opening Home Assistant", admin: true },
  { id: "backups", icon: "backup", color: "blue", title: "Backups", text: "Copies of backups, and HassFleet's own backup", admin: true },
  { id: "appearance", icon: "palette", color: "purple", title: "Appearance", text: "Light, dark or follow your system" },
  { id: "security", icon: "shield", color: "red", title: "Security", text: "Two-factor sign-in, passkeys, password and sessions" },
  { id: "about", icon: "info", color: "grey", title: "About", text: "Version, what's new and earlier versions" },
];
const settingsTitle = () => (SETTINGS.find((x) => x.id === S.settingsTab) || {}).title || "Settings";

function settingsPage() {
  const s = S.settings;
  if (!s) return `<div class="content narrow"><div class="card"><div class="empty" style="padding-top:20px">Loading…</div></div></div>`;
  switch (S.settingsTab) {
    case "people": return usersPage();
    case "connectors": return connectorsSettings(s);
    case "backups": return backupSettings(s);
    case "notifications": return notifySettings();
    case "appearance": return appearanceSettings();
    case "security": return securitySettings(s);
    case "about": return aboutPage();
  }
  const rows = SETTINGS.filter((x) => !x.admin || isAdmin()).map((x) => `
    <a class="li setting-row" href="#/settings/${x.id}"><span class="avatar-ic tint-${x.color}">${ic(x.icon)}</span>
      <div class="txt"><div class="t1">${x.title}</div><div class="t2">${x.id === "about" ? `HassFleet ${esc(S.me.version)} · ` : ""}${x.text}</div></div>
      ${ic("chevron", "s chev")}</a>`).join("");
  return `<div class="content narrow"><section class="card settings-list">${rows}</section></div>`;
}

function appearanceSettings() {
  const t = getTheme();
  return `<div class="content narrow"><section class="card"><h2>Theme</h2><div class="card-content">
      <div class="theme-choices" role="radiogroup" aria-label="Theme">${["auto", "light", "dark"].map((v) => `
        <label><input type="radio" name="theme" value="${v}" ${t === v ? "checked" : ""}>${ic(THEME_ICON[v], "s")}${THEME_LABEL[v]}</label>`).join("")}</div>
      <p class="muted" style="margin:12px 0 0;font-size:12px">Saved in this browser.</p>
    </div></section></div>`;
}

function connectorsSettings(s) {
  if (!isAdmin()) return "";
  return `<div class="content narrow"><form class="card" id="set-form"><h2>Connectors</h2><div class="card-content">
      <div class="field"><label for="pa">Domain or IP address for connectors</label><input id="pa" value="${esc(s.public_address)}"><span class="hint">Where connectors dial in. Used in new connection keys.</span></div>
      <div class="field"><label for="ps">Check every (seconds)</label><input id="ps" type="number" min="30" max="3600" value="${esc(s.poll_seconds)}"></div>
      <div class="field"><label for="bd">Warn when the last backup is older than (days)</label><input id="bd" type="number" min="1" max="90" value="${esc(s.backup_days)}"></div>
      <p class="muted" style="font-size:12px">Certificate fingerprint: <span class="mono">${esc(s.fingerprint)}</span></p>
    </div><div class="card-actions"><span></span><div class="right"><button class="btn filled" type="submit">Save</button></div></div></form>
    <form class="card" id="od-form"><h2>Open Home Assistant</h2><div class="card-content">
      <p class="muted" style="margin-top:0">People can open an instance's Home Assistant from HassFleet, also when that instance cannot be reached from outside. Every instance gets its own address, such as <span class="mono">julian.${esc(s.open_domain || "ha.example.com")}</span>.</p>
      <div class="field"><label for="od">Domain for instances</label><input id="od" value="${esc(s.open_domain || "")}" placeholder="ha.example.com" autocapitalize="off" spellcheck="false"><span class="hint">Empty means nobody can open an instance through HassFleet.</span></div>
      <p class="muted" style="margin:0">It needs two things: a DNS record for <span class="mono">*.${esc((s.open_domain || "ha.example.com").replace(/:\d+$/, ""))}</span>, and the same name in your reverse proxy (for example Zoraxy), with a wildcard certificate, to the address of this dashboard.</p>
    </div><div class="card-actions"><span class="muted">${s.open_domain ? "Switch it on per instance, on the instance's page" : ""}</span><div class="right">${s.open_test ? `<a class="btn plain" href="${esc(s.open_test)}" target="_blank" rel="noopener noreferrer">Test</a>` : ""}<button class="btn filled" type="submit">Save</button></div></div></form></div>`;
}

function backupSettings(s) {
  if (!isAdmin()) return "";
  const on = S.instances.filter((i) => i.copy_backups);
  const used = s.disk_total ? Math.round(((s.disk_total - s.disk_free) / s.disk_total) * 100) : null;
  return `<div class="content narrow"><form class="card" id="bk-form"><h2>Backups in HassFleet</h2><div class="card-content">
      <div class="field"><label for="kc">Copies to keep per instance</label><input id="kc" type="number" min="1" max="50" value="${esc(s.keep_copies || 3)}"><span class="hint">When there are more, the oldest copy is removed. Lowering it removes the oldest copies right away.</span></div>
    </div>
    <div class="kv">
      <div class="k">Stored</div><div>${s.copies ? `${s.copies} cop${s.copies === 1 ? "y" : "ies"} · ${sizeText(s.copies_size)}` : "No copies yet"}</div>
      ${used !== null ? `<div class="k">Free space</div><div>${sizeText(s.disk_free)} free on the disk of HassFleet<div class="meter ${used >= DISK_FULL ? "high" : ""}"><span style="width:${used}%"></span></div></div>` : ""}
      <div class="k">Copy automatically</div><div>${on.length ? on.map((i) => `<a href="#/instance/${encodeURIComponent(i.id)}">${esc(i.name)}</a>`).join(", ") : "None yet. Switch it on in the Backups card of an instance."}</div>
    </div>
    <div class="card-actions"><span class="muted">A failed or damaged copy is sent as a backup notification</span><div class="right"><button class="btn filled" type="submit">Save</button></div></div></form>
    <form class="card" id="sb-form"><h2>HassFleet's own backup</h2>
    <div class="li short"><span class="avatar-ic blue">${ic("shield")}</span><div class="txt"><div class="t1">Instances, people, settings and keys</div><div class="t2">Without it, every connector needs a new key when this machine breaks.</div></div></div>
    <div class="kv">
      <div class="k">Last download</div><div>${s.self_backup_at ? esc(ago(s.self_backup_at)) : `<span class="warn-text">Never</span>`}</div>
      <div class="k">Not included</div><div>Backup copies${s.copies ? ` (${sizeText(s.copies_size)})` : ""}</div>
    </div>
    <div class="card-content">
      <div class="field"><label for="sbp">Password for the backup</label><input id="sbp" type="password" autocomplete="new-password" minlength="10" maxlength="200" required><span class="hint">At least 10 characters. Without this password the backup cannot be opened.</span></div>
      <div class="field"><label for="sbp2">Repeat password</label><input id="sbp2" type="password" autocomplete="new-password" maxlength="200" required></div>
    </div>
    <div class="card-actions"><span class="muted">Restore it in the setup of a new HassFleet</span><div class="right"><button class="btn filled" type="submit">${ic("download", "xs")}Download</button></div></div></form></div>`;
}

// downloadSelfBackup asks who it is, then saves the encrypted file.
async function downloadSelfBackup(backupPassword) {
  const v = await stepUpDialog("Download HassFleet's own backup", "The file holds the keys to your instances, so confirm it's you.", "Download");
  if (!v) return false;
  const res = await fetch("/api/self-backup", {
    method: "POST", credentials: "same-origin", headers: { "X-HassFleet": "1", "Content-Type": "application/json" },
    body: JSON.stringify({ backup_password: backupPassword, password: v.password, code: v.code }),
  });
  if (!res.ok) throw new Error(sentence(((await res.json().catch(() => null)) || {}).error || `Request failed (${res.status})`));
  const name = (/filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") || "") || [])[1] || "hassfleet.hfbackup";
  const a = document.createElement("a");
  a.href = URL.createObjectURL(await res.blob());
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60000);
  return true;
}

// ---- notifications ------------------------------------------------------------------

const NOTIFY_KINDS = [
  ["offline", "An instance is offline", "After the minutes below, and again when it is back."],
  ["integration", "An integration fails to set up", "For example a cloud integration that cannot reach its service; and when it works again."],
  ["update_result", "An update is done or did not work", "What was updated, and what was not."],
  ["updates", "New updates are available", "Once per new version."],
  ["backup", "Backups", "The last backup is older than the backup warning under Connectors, or a backup or copy failed; and when a new one is made."],
  ["health", "A disk fills up or a battery runs low", "When a disk is 90% full or a battery drops to 20% or lower."],
  ["security", "Sign-in problems and account changes", "Failed sign-ins, new passkeys, password, people and rights."],
];

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

function weeklyCard(n) {
  const w = n.weekly, saved = (S.notify || {}).weekly || {};
  if (!w) return "";
  const channel = n.ha_enabled || n.mail_enabled;
  const opts = (list, cur) => list.map(([v, l]) => `<option value="${v}" ${v === cur ? "selected" : ""}>${l}</option>`).join("");
  const next = saved.on && saved.next && channel ? new Date(saved.next) : null;
  return `<section class="card"><h2>Weekly summary</h2><div class="card-content">
      <label class="check nk"><input type="checkbox" id="nwk" ${w.on ? "checked" : ""}><span><span class="t1">Send a summary every week</span></span></label>
      <div class="nt-fields ${w.on ? "" : "off"}"><div class="row2">
        <div class="field grow"><label for="nwd">Day</label><select id="nwd" class="select">${opts([1, 2, 3, 4, 5, 6, 0].map((d) => [d, WEEKDAYS[d]]), w.day)}</select></div>
        <div class="field grow"><label for="nwh">Time</label><select id="nwh" class="select">${opts([...Array(24).keys()].map((h) => [h, `${String(h).padStart(2, "0")}:00`]), w.hour)}</select></div>
      </div></div>
      <p class="muted" style="margin:0">By e-mail you get the full table. Through Home Assistant you get a short version with only what needs you.</p>
      ${w.on && !channel ? `<p class="warn-text" style="margin:8px 0 0">Switch on Home Assistant or e-mail above, or it goes nowhere.</p>` : ""}
    </div><div class="card-actions"><span class="muted">${next ? `Next one ${WEEKDAYS[next.getDay()]} ${dayShort(next)}, ${next.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}` : ""}</span><div class="right"><button class="btn plain" type="button" data-nt="weekly" ${channel ? "" : "disabled"}>Send now</button></div></div></section>`;
}

async function sendWeekly() {
  try {
    await saveNotify(true);
    toast("Sending the summary…");
    await api("POST", "/api/notify/weekly");
    toast("Summary sent");
  } catch (err) { toast(err.message); }
  S.notify = await api("GET", "/api/notify").catch(() => S.notify);
  renderPage();
}

async function loadNotify() {
  S.notify = await api("GET", "/api/notify").catch(() => null);
  S.notifyDraft = null;
  const n = S.notify;
  if (n && n.ha_instance && !(S.notifyServices || {})[n.ha_instance]) loadNotifyServices(n.ha_instance, false);
}

async function loadNotifyServices(id, rerender = true) {
  S.notifyServices = S.notifyServices || {};
  S.notifyServices[id] = { loading: true };
  if (rerender) renderPage();
  try { S.notifyServices[id] = { list: await api("GET", "/api/notify/services?instance=" + encodeURIComponent(id)) }; }
  catch (err) { S.notifyServices[id] = { error: err.message }; }
  if (route() === "settings" && S.settingsTab === "notifications") renderPage();
}

// readNotifyForm keeps what was typed, so a refresh does not lose it.
function readNotifyForm() {
  const f = $("#nt-form");
  if (!f) return S.notifyDraft || S.notify;
  const v = (id) => $("#" + id, f).value.trim();
  const kinds = {};
  NOTIFY_KINDS.forEach(([k]) => { kinds[k] = $("#nk-" + k, f).checked; });
  return {
    kinds, offline_minutes: +v("nom") || 5,
    ha_enabled: $("#nha", f).checked, ha_instance: v("nhi"), ha_service: v("nhs"),
    mail_enabled: $("#nml", f).checked, mail_host: v("nmh"), mail_port: +v("nmp") || 587, mail_security: v("nms"),
    mail_user: v("nmu"), mail_password: $("#nmw", f).value, has_password: (S.notify || {}).has_password,
    mail_from: v("nmf"), mail_to: v("nmt").split(/[,;\s]+/).filter(Boolean),
    last_error: (S.notify || {}).last_error, last_sent: (S.notify || {}).last_sent,
    weekly: $("#nwk", f) ? { on: $("#nwk", f).checked, day: +v("nwd"), hour: +v("nwh") } : undefined,
  };
}

function channelState(n, ch) {
  const err = (n.last_error || {})[ch], sent = (n.last_sent || {})[ch];
  if (err) return `<p class="err-text" style="margin:8px 0 0;font-size:12px">Last try failed: ${esc(err)}</p>`;
  if (sent) return `<p class="muted" style="margin:8px 0 0;font-size:12px">Last sent ${esc(ago(sent))}.</p>`;
  return "";
}

function notifySettings() {
  if (!isAdmin()) return "";
  const n = S.notifyDraft || S.notify;
  if (!n) return `<div class="content narrow"><div class="card"><div class="empty" style="padding-top:20px">Loading…</div></div></div>`;
  const svc = (S.notifyServices || {})[n.ha_instance] || {};
  const insts = (S.instances || []).slice().sort((a, b) => a.name.localeCompare(b.name));
  let svcField;
  if (!n.ha_instance) svcField = `<select id="nhs" class="select" disabled><option value="">Choose an instance first</option></select>`;
  else if (svc.loading) svcField = `<select id="nhs" class="select" disabled><option value="${esc(n.ha_service)}">Loading…</option></select>`;
  else if (svc.error) svcField = `<select id="nhs" class="select"><option value="${esc(n.ha_service)}">${esc(n.ha_service || "—")}</option></select><span class="hint err-text">${esc(svc.error)}</span>`;
  else {
    const list = svc.list || [];
    const opts = list.includes(n.ha_service) || !n.ha_service ? list : [n.ha_service, ...list];
    svcField = `<select id="nhs" class="select"><option value="">Choose…</option>${opts.map((s) => `<option value="${esc(s)}" ${s === n.ha_service ? "selected" : ""}>notify.${esc(s)}</option>`).join("")}</select>
      <span class="hint">mobile_app_… sends to a phone with the Companion app. persistent_notification shows it in Home Assistant itself.</span>`;
  }
  const chk = (id, on, label, hint = "") => `<label class="check nk"><input type="checkbox" id="${id}" ${on ? "checked" : ""}><span><span class="t1">${label}</span>${hint ? `<span class="t2">${hint}</span>` : ""}</span></label>`;
  return `<div class="content narrow"><form id="nt-form" autocomplete="off">
    <section class="card"><h2>Notify me when</h2><div class="card-content">
      ${NOTIFY_KINDS.map(([k, l, h]) => chk("nk-" + k, n.kinds[k], l, h)).join("")}
      <div class="field" style="margin-top:12px"><label for="nom">Offline for at least (minutes)</label><input id="nom" type="number" min="1" max="1440" value="${esc(n.offline_minutes)}"><span class="hint">Short drops, such as a connector restarting for an update, are not sent.</span></div>
      <p class="muted" style="margin:0;font-size:12px">Alerts that follow each other within 20 seconds are sent as one message.</p>
    </div></section>

    <section class="card"><h2>Home Assistant</h2><div class="card-content">
      ${chk("nha", n.ha_enabled, "Send through Home Assistant", "Uses a notify service on one of your instances, for example your phone's Companion app.")}
      <div class="nt-fields ${n.ha_enabled ? "" : "off"}">
        <div class="field"><label for="nhi">Instance</label><select id="nhi" class="select"><option value="">Choose…</option>${insts.map((i) => `<option value="${esc(i.id)}" ${i.id === n.ha_instance ? "selected" : ""}>${esc(i.name)}</option>`).join("")}</select>
          <span class="hint">Pick an instance that is online most of the time. Needs connector 0.5.0 or later.</span></div>
        <div class="field"><label for="nhs">Notify service</label>${svcField}</div>
        ${channelState(n, "ha")}
      </div>
    </div><div class="card-actions"><span></span><div class="right"><button class="btn plain" type="button" data-nt="test-ha" ${n.ha_enabled ? "" : "disabled"}>Send test</button></div></div></section>

    <section class="card"><h2>E-mail</h2><div class="card-content">
      ${chk("nml", n.mail_enabled, "Send by e-mail", "Through your own mail server (SMTP).")}
      <div class="nt-fields ${n.mail_enabled ? "" : "off"}">
        <div class="row2">
          <div class="field grow"><label for="nmh">Mail server</label><input id="nmh" value="${esc(n.mail_host)}" placeholder="smtp.example.com"></div>
          <div class="field port"><label for="nmp">Port</label><input id="nmp" type="number" min="1" max="65535" value="${esc(n.mail_port)}"></div>
        </div>
        <div class="field"><label for="nms">Encryption</label><select id="nms" class="select">
          ${[["starttls", "STARTTLS (usually port 587)"], ["tls", "TLS (usually port 465)"], ["none", "None (only for a server on this machine)"]].map(([v, l]) => `<option value="${v}" ${v === n.mail_security ? "selected" : ""}>${l}</option>`).join("")}</select></div>
        <div class="row2">
          <div class="field grow"><label for="nmu">Username</label><input id="nmu" value="${esc(n.mail_user)}" autocomplete="off"><span class="hint">Leave empty if the server needs no sign-in.</span></div>
          <div class="field grow"><label for="nmw">Password</label><input id="nmw" type="password" value="${esc(n.mail_password || "")}" autocomplete="new-password" placeholder="${n.has_password ? "Saved; type to replace" : ""}"><span class="hint">Stored encrypted.</span></div>
        </div>
        <div class="field"><label for="nmf">From</label><input id="nmf" value="${esc(n.mail_from)}" placeholder="HassFleet <fleet@example.com>"></div>
        <div class="field"><label for="nmt">To</label><input id="nmt" value="${esc((n.mail_to || []).join(", "))}" placeholder="you@example.com"><span class="hint">Separate more addresses with commas.</span></div>
        ${channelState(n, "mail")}
      </div>
    </div><div class="card-actions"><span></span><div class="right"><button class="btn plain" type="button" data-nt="test-mail" ${n.mail_enabled ? "" : "disabled"}>Send test</button></div></div></section>

    ${weeklyCard(n)}

    <div class="form-end"><button class="btn filled" type="submit">Save</button></div>
  </form></div>`;
}

async function saveNotify(quiet = false) {
  const v = readNotifyForm();
  const body = { ...v };
  delete body.has_password; delete body.last_error; delete body.last_sent; delete body.weekly;
  await api("PUT", "/api/notify", body);
  // The time is in the time zone of this browser; the mail links to this address.
  if (v.weekly) await api("PUT", "/api/notify/weekly", { ...v.weekly, zone: Intl.DateTimeFormat().resolvedOptions().timeZone, url: location.origin });
  await loadNotify();
  if (!quiet) toast("Notifications saved");
}

async function testNotify(ch) {
  try {
    await saveNotify(true);
    toast("Sending a test…");
    await api("POST", "/api/notify/test", { channel: ch });
    toast(ch === "ha" ? "Test sent through Home Assistant" : "Test e-mail sent");
  } catch (err) { toast(err.message); }
  S.notify = await api("GET", "/api/notify").catch(() => S.notify);
  renderPage();
}

function securitySettings(s) {
  return `<div class="content narrow">
    ${securityCard()}
    <form class="card" id="pw-form"><h2>Password</h2><div class="card-content">
      <input type="text" autocomplete="username" value="${esc(s.username)}" hidden>
      <div class="field"><label for="pc">Current password</label><input id="pc" type="password" autocomplete="current-password"></div>
      <div class="field"><label for="pk">Code from your authenticator app</label><input id="pk" inputmode="numeric" autocomplete="one-time-code" maxlength="9"><span class="hint">Or a recovery code.</span></div>
      <div class="field"><label for="pn">New password</label><input id="pn" type="password" autocomplete="new-password"><span class="hint">At least 10 characters. Other sessions are logged out.</span></div>
    </div><div class="card-actions"><span></span><div class="right"><button class="btn filled" type="submit">Change password</button></div></div></form>
  </div>`;
}

// ---- what's new and about --------------------------------------------------------------

const REPO = "https://github.com/BlameTheDNS/HassFleet";
const vparts = (v) => String(v).split(".").map((n) => parseInt(n, 10) || 0);
function vcmp(a, b) {
  const x = vparts(a), y = vparts(b);
  for (let i = 0; i < 3; i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) - (y[i] || 0);
  return 0;
}
const known = (v) => RELEASES.some((r) => r.version === v);

function releaseBars(list, running, openFirst) {
  return list.map((r, n) => `<details class="release" ${openFirst && n === 0 ? "open" : ""}>
    <summary><span class="rel-v">v${esc(r.version)}</span>${r.version === running ? `<span class="tag">Running</span>` : ""}
      <span class="rel-n">${r.notes.length} change${r.notes.length === 1 ? "" : "s"}</span>${ic("chevron", "s rel-chev")}</summary>
    <ul>${r.notes.map((t) => `<li>${esc(t)}</li>`).join("")}</ul></details>`).join("");
}

// showWhatsNew opens the notes of versions this browser has not seen yet.
// A browser that never saw any gets only the running version's notes.
function showWhatsNew(all = false) {
  const running = S.me && S.me.version;
  if (!running || !known(running) || $("#dialog")) return;
  const seen = localStorage.getItem("hf-seen-version");
  let list;
  if (all) list = RELEASES.slice(0, 6);
  else if (!seen) list = RELEASES.filter((r) => r.version === running);
  else list = RELEASES.filter((r) => vcmp(r.version, seen) > 0 && vcmp(r.version, running) <= 0);
  if (!list.length) return;
  const d = openDialog(`What's new in ${esc(list[0].version)}?`, `<div class="releases">${releaseBars(list, running, true)}</div>`,
    `<a class="btn plain" href="${REPO}/releases" target="_blank" rel="noopener">${ic("open", "xs")}All releases</a><button class="btn filled" data-x="ok">Close</button>`);
  d.el.querySelector(".dialog").classList.add("wide-dialog");
  const done = () => { localStorage.setItem("hf-seen-version", running); closeDialog(); };
  d.actions.querySelector("[data-x=ok]").onclick = done;
  d.el.querySelector("[data-close]").onclick = done;
}

function aboutPage() {
  const v = S.me.version;
  return `<div class="content narrow">
    <section class="card"><div class="about-head"><img src="icon.svg" alt="" width="48" height="48">
      <div><div class="t1">HassFleet</div><div class="muted">Manage many Home Assistant instances from one place</div></div>
      <span class="tag big">${esc(v)}</span></div>
      <div class="card-actions"><span></span><div class="right">
        <button class="btn plain" data-a="whats-new">${ic("star", "xs")}What's new</button>
        <a class="btn plain" href="${REPO}${known(v) ? `/releases/tag/v${encodeURIComponent(v)}` : "/releases"}" target="_blank" rel="noopener">${ic("open", "xs")}Release notes</a>
        <a class="btn plain" href="${REPO}/issues" target="_blank" rel="noopener">${ic("open", "xs")}Report a problem</a>
      </div></div></section>
    <section class="card"><h2>Versions</h2><div class="card-content releases">${releaseBars(RELEASES, v, false)}</div></section>
  </div>`;
}

async function loadSettings() {
  S.settings = await api("GET", "/api/settings").catch(() => null);
  S.security = await api("GET", "/api/security").catch(() => null);
}

function securityCard() {
  const sec = S.security;
  if (!sec) return "";
  const pk = sec.passkeys || [];
  return `<section class="card"><h2>Security</h2>
    <div class="li short"><span class="avatar-ic blue">${ic("shield")}</span><div class="txt"><div class="t1">Two-factor sign-in is on</div>
      <div class="t2">${sec.recovery_left} of 10 recovery codes left${sec.recovery_left < 3 ? ` · <span class="err-text">make new ones</span>` : ""}</div></div></div>
    <div class="li short"><span class="avatar-ic">${ic("key")}</span><div class="txt"><div class="t1">Passkeys</div>
      <div class="t2">${passkeysAvailable() ? "Sign in with your fingerprint, face or device PIN. A passkey replaces password and code." : "Passkeys need HTTPS. Open HassFleet through its HTTPS address (for example via your reverse proxy) to add one."}</div></div></div>
    ${pk.map((p) => `<div class="li short sub"><div class="txt"><div>${esc(p.name)}</div><div class="t2">${esc(p.rp_id)} · added ${esc(new Date(p.created).toLocaleDateString())}${p.last_used ? ` · last used ${esc(ago(p.last_used))}` : " · never used"}</div></div>
      <button class="btn danger" data-sec="pk-del" data-id="${esc(p.id)}" data-name="${esc(p.name)}">Remove</button></div>`).join("")}
    <div class="card-actions"><span class="muted">${sec.sessions} active session${sec.sessions === 1 ? "" : "s"}</span><div class="right">
      ${sec.sessions > 1 ? `<button class="btn plain" data-sec="others">Log out other sessions</button>` : ""}
      <button class="btn plain" data-sec="recovery">New recovery codes</button>
      <button class="btn plain" data-sec="totp">Replace authenticator</button>
      ${passkeysAvailable() ? `<button class="btn filled" data-sec="pk-add">${ic("plus", "xs")}Add passkey</button>` : ""}
    </div></div></section>`;
}

// stepUpDialog asks for the password and a code again before a sensitive
// change. Resolves to {password, code, name} or null.
function stepUpDialog(title, text, okLabel, extra = "") {
  return new Promise((resolve) => {
    const d = openDialog(title, `<p class="muted" style="margin-top:0">${text}</p>
      <form id="su-form">${extra}
        <div class="field"><label for="sup">Password</label><input id="sup" type="password" autocomplete="current-password"></div>
        <div class="field"><label for="suc">Code from your authenticator app</label><input id="suc" inputmode="numeric" autocomplete="one-time-code" maxlength="9"><span class="hint">Or a recovery code.</span></div>
        <button type="submit" hidden></button>
      </form>`,
      `<button class="btn plain" data-x="cancel">Cancel</button><button class="btn filled" data-x="ok">${okLabel}</button>`);
    (extra ? $("#suname") : $("#sup")).focus();
    const done = (v) => { closeDialog(); resolve(v); };
    const ok = () => done({ password: $("#sup").value, code: $("#suc").value.trim(), name: $("#suname") ? $("#suname").value.trim() : "" });
    d.actions.querySelector("[data-x=cancel]").onclick = () => done(null);
    d.actions.querySelector("[data-x=ok]").onclick = ok;
    $("#su-form").onsubmit = (e) => { e.preventDefault(); ok(); };
    d.el.querySelector("[data-close]").onclick = () => done(null);
  });
}

function showCodesDialog(title, text, codes) {
  const d = openDialog(title, `<p class="muted" style="margin-top:0">${text}</p>${recoveryBlock(codes)}`,
    `<span></span><button class="btn filled" data-x="done">Done</button>`);
  wireRecovery(d.el, codes);
  d.actions.querySelector("[data-x=done]").onclick = closeDialog;
}

async function securityAction(kind, el) {
  try {
    if (kind === "others") {
      await api("POST", "/api/security/logout-others");
      toast("Other sessions logged out");
    } else if (kind === "recovery") {
      const v = await stepUpDialog("New recovery codes", "Your old recovery codes stop working.", "Make new codes");
      if (!v) return;
      const r = await api("POST", "/api/security/recovery", v);
      showCodesDialog("Your new recovery codes", "Each code works once. Store them somewhere safe.", r.recovery_codes);
    } else if (kind === "totp") {
      const v = await stepUpDialog("Replace authenticator", "You will scan a new QR code. The current app stops working once the new one is confirmed.", "Continue");
      if (!v) return;
      const t = await api("POST", "/api/2fa/begin", v);
      const d = openDialog("Scan the new QR code", `<div class="qr"><img src="${esc(t.qr)}" alt="QR code" width="180" height="180"></div>
        <p class="muted" style="font-size:12px">Key: <span class="mono">${esc(t.secret.replace(/(.{4})/g, "$1 ").trim())}</span></p>
        <div class="field"><label for="rtc">Code from the new app</label><input id="rtc" inputmode="numeric" autocomplete="one-time-code" maxlength="6"></div>`,
        `<button class="btn plain" data-x="cancel">Cancel</button><button class="btn filled" data-x="ok">Verify</button>`);
      $("#rtc").focus();
      d.actions.querySelector("[data-x=cancel]").onclick = closeDialog;
      await new Promise((resolve) => {
        d.actions.querySelector("[data-x=ok]").onclick = async () => {
          try {
            const r = await api("POST", "/api/2fa/confirm", { code: $("#rtc").value.trim() });
            closeDialog();
            showCodesDialog("Your new recovery codes", "The authenticator is replaced and other sessions are logged out. Your recovery codes are new too.", r.recovery_codes);
            resolve();
          } catch (err) { toast(err.message); }
        };
      });
    } else if (kind === "pk-add") {
      const v = await stepUpDialog("Add a passkey", "Confirm it's you, then follow your browser or phone.", "Continue",
        `<div class="field"><label for="suname">Name</label><input id="suname" placeholder="e.g. iPhone, YubiKey, Windows Hello" maxlength="60"></div>`);
      if (!v) return;
      const opts = await api("POST", "/api/passkeys/begin", { password: v.password, code: v.code });
      const cred = await navigator.credentials.create({ publicKey: creationOptions(opts.publicKey) });
      await api("POST", `/api/passkeys/finish?name=${encodeURIComponent(v.name || "Passkey")}`, attestationJSON(cred));
      toast("Passkey added");
    } else if (kind === "pk-del") {
      const v = await stepUpDialog(`Remove ${esc(el.dataset.name)}?`, "You can no longer sign in with this passkey.", "Remove");
      if (!v) return;
      await api("DELETE", `/api/passkeys/${encodeURIComponent(el.dataset.id)}`, v);
      toast("Passkey removed");
    }
  } catch (err) {
    toast(err.name === "NotAllowedError" ? "Cancelled" : err.message);
  }
  await loadSettings();
  renderPage();
}

// ---- rights helpers ------------------------------------------------------------------

const LEVELS = ["view", "update", "manage"];
const LEVEL_LABEL = { view: "View", update: "Update", manage: "Manage" };
const LEVEL_HINT = {
  view: "See status, updates, repairs and activity",
  update: "Also install updates and check now",
  manage: "Also rename, connection keys, remove, and add instances to the group",
};
const levelRank = (l) => LEVELS.indexOf(l) + 1;
const isAdmin = () => !!(S.me && S.me.user && S.me.user.role === "admin");
const can = (i, l) => levelRank(i.access) >= levelRank(l);
const groupName = (id) => (S.groups.find((g) => g.id === id) || {}).name || "";
const canAdd = () => isAdmin() || S.groups.some((g) => g.access === "manage");

function accessSummary(role, access) {
  if (role === "admin") return "Admin · everything";
  if (!access || !access.length) return "No access yet";
  const instName = (id) => (S.instances.find((i) => i.id === id) || {}).name || "removed instance";
  const allGroups = S.allGroups || S.groups;
  return access.map((g) => `${g.group ? ((allGroups.find((x) => x.id === g.group) || {}).name || "removed group") : instName(g.instance)}: ${LEVEL_LABEL[g.level]}`).join(" · ");
}

// ---- users page ----------------------------------------------------------------------

async function loadUsers() {
  S.users = await api("GET", "/api/users").catch(() => null);
  S.allGroups = S.groups;
}

function usersPage() {
  const u = S.users;
  if (!u) return `<div class="content narrow"><div class="card"><div class="empty" style="padding-top:20px">Loading…</div></div></div>`;
  const users = u.users.map((x) => `
    <div class="li"><span class="avatar-ic ${x.role === "admin" ? "blue" : ""}">${ic("person")}</span>
      <div class="txt"><div class="t1">${esc(x.username)}${x.you ? `<span class="tag">You</span>` : ""}</div>
        <div class="t2">${esc(accessSummary(x.role, x.access))}</div>
        <div class="t2">${x.two_factor ? "Two-factor on" : `<span class="err-text">Two-factor not set up yet</span>`}${x.passkeys ? ` · ${x.passkeys} passkey${x.passkeys === 1 ? "" : "s"}` : ""} · ${x.last_login ? `last login ${esc(ago(x.last_login))}` : "never logged in"}</div></div>
      <div class="row-actions">
        <button class="btn plain" data-u="edit" data-id="${esc(x.id)}">Rights</button>
        ${x.you ? "" : `<button class="icon-btn sm" data-u="menu" data-id="${esc(x.id)}" aria-label="More for ${esc(x.username)}">${ic("dots")}</button>`}
      </div></div>`).join("");
  const invites = u.invites.map((iv) => `
    <div class="li short"><span class="avatar-ic">${ic("link")}</span>
      <div class="txt"><div>${iv.kind === "reset" ? `Sign-in reset for <b>${esc(iv.username)}</b>` : `New ${iv.role === "admin" ? "admin" : "user"}`}</div>
        <div class="t2">${iv.kind === "new" ? `${esc(accessSummary(iv.role, iv.access))} · ` : ""}made by ${esc(iv.by)} · expires ${esc(until(iv.expires))}</div></div>
      <button class="btn plain" data-u="withdraw" data-id="${esc(iv.id)}">Withdraw</button></div>`).join("");
  const count = (gid) => S.instances.filter((i) => i.group === gid).length;
  const groups = S.groups.map((g) => `
    <div class="li short"><span class="avatar-ic">${ic("folder")}</span>
      <div class="txt"><div>${esc(g.name)}</div><div class="t2">${count(g.id)} instance${count(g.id) === 1 ? "" : "s"}</div></div>
      <div class="row-actions"><button class="btn plain" data-u="g-rename" data-id="${esc(g.id)}">Rename</button>
        <button class="btn danger" data-u="g-delete" data-id="${esc(g.id)}">Remove</button></div></div>`).join("");
  return `<div class="content narrow">
    <section class="card"><h2>People</h2>${users}
      <div class="card-actions"><span class="muted">Everyone signs in with a password and an authenticator app.</span><div class="right">
        <button class="btn filled" data-u="invite">${ic("plus", "xs")}Invite person</button></div></div></section>
    ${invites ? `<section class="card"><h2>Open invite links</h2>${invites}</section>` : ""}
    <section class="card"><h2>Groups</h2>
      ${groups || `<div class="card-content"><p class="muted" style="margin:0">Groups bundle instances, for example <i>Family</i> or <i>Customers</i>. Give users rights on a whole group, and move instances into a group from their ⋮ menu.</p></div>`}
      <div class="card-actions"><span></span><div class="right"><button class="btn ${groups ? "plain" : "filled"}" data-u="g-add">${ic("plus", "xs")}Add group</button></div></div></section>
  </div>`;
}

function until(t) {
  const h = Math.round((new Date(t) - Date.now()) / 3600000);
  return h <= 1 ? "within an hour" : `in ${h} hours`;
}

// accessDialog edits a role and rights. Resolves to {role, access} or null.
function accessDialog(title, init, okLabel) {
  return new Promise((resolve) => {
    const cur = {};
    for (const g of init.access || []) cur[g.group ? `g:${g.group}` : `i:${g.instance}`] = g.level;
    const sel = (key) => `<select data-k="${esc(key)}" aria-label="Level">
      <option value="">No access</option>${LEVELS.map((l) => `<option value="${l}" ${cur[key] === l ? "selected" : ""}>${LEVEL_LABEL[l]}</option>`).join("")}</select>`;
    const groups = S.groups.map((g) => {
      const n = S.instances.filter((i) => i.group === g.id).length;
      return `<div class="acc-row"><span>${ic("folder", "s")}<b>${esc(g.name)}</b> <span class="muted">${n} instance${n === 1 ? "" : "s"}</span></span>${sel(`g:${g.id}`)}</div>`;
    }).join("");
    const insts = [...S.instances].sort((a, b) => (groupName(a.group) || "￿").localeCompare(groupName(b.group) || "￿") || a.name.localeCompare(b.name))
      .map((i) => `<div class="acc-row"><span>${esc(i.name)}${i.group ? ` <span class="muted">· ${esc(groupName(i.group))}</span>` : ""}</span>${sel(`i:${i.id}`)}</div>`).join("");
    const d = openDialog(esc(title), `
      <div class="choices">
        <label class="choice"><input type="radio" name="role" value="user" ${init.role !== "admin" ? "checked" : ""}><div><div class="t1">User</div><div class="t2">Only the groups and instances you choose below.</div></div></label>
        <label class="choice"><input type="radio" name="role" value="admin" ${init.role === "admin" ? "checked" : ""}><div><div class="t1">Admin</div><div class="t2">Everything, including users, groups and settings.</div></div></label>
      </div>
      <div id="acc-rights" ${init.role === "admin" ? "hidden" : ""}>
        <dl class="legend">${LEVELS.map((l) => `<dt>${LEVEL_LABEL[l]}</dt><dd>${LEVEL_HINT[l]}</dd>`).join("")}</dl>
        ${groups ? `<h3 class="acc-h">Groups</h3>${groups}` : ""}
        ${insts ? `<h3 class="acc-h">Single instances</h3><p class="muted acc-note">Adds to what the instance's group gives. The highest level counts.</p>${insts}` : `<p class="muted">Add instances first.</p>`}
      </div>`,
      `<button class="btn plain" data-x="cancel">Cancel</button><button class="btn filled" data-x="ok">${esc(okLabel)}</button>`);
    d.el.querySelector(".dialog").classList.add("wide-dialog");
    d.body.addEventListener("change", (e) => {
      if (e.target.name === "role") $("#acc-rights").hidden = e.target.value === "admin";
    });
    const done = (v) => { closeDialog(); resolve(v); };
    d.actions.querySelector("[data-x=cancel]").onclick = () => done(null);
    d.el.querySelector("[data-close]").onclick = () => done(null);
    d.actions.querySelector("[data-x=ok]").onclick = () => {
      const role = d.body.querySelector("input[name=role]:checked").value;
      const access = [];
      d.body.querySelectorAll("select[data-k]").forEach((s) => {
        if (!s.value) return;
        const [kind, id] = [s.dataset.k.slice(0, 1), s.dataset.k.slice(2)];
        access.push(kind === "g" ? { group: id, level: s.value } : { instance: id, level: s.value });
      });
      done({ role, access });
    };
  });
}

function linkDialog(title, text, token) {
  const link = `${location.origin}${location.pathname}#/invite/${token}`;
  const d = openDialog(esc(title), `<p class="muted" style="margin-top:0">${text}</p>
    <div class="copybox"><span class="mono" id="inv-link">${esc(link)}</span>
      <button class="icon-btn sm" data-x="copy" aria-label="Copy link">${ic("copy", "s")}</button></div>
    <p class="muted" style="font-size:12px">Works once and expires in 48 hours. Send it through a channel you trust; anyone with the link can use it.</p>`,
    `<span></span><button class="btn filled" data-x="done">Done</button>`);
  d.body.querySelector("[data-x=copy]").onclick = () => copyText(link, $("#inv-link"));
  d.actions.querySelector("[data-x=done]").onclick = closeDialog;
}

async function userAction(kind, el) {
  const id = el.dataset.id;
  const user = S.users && S.users.users.find((x) => x.id === id);
  try {
    if (kind === "invite") {
      const v = await accessDialog("Invite person", { role: "user", access: [] }, "Make invite link");
      if (!v) return;
      if (v.role === "admin") {
        const s = await stepUpDialog("Invite an admin", "An admin can do everything. Confirm it's you.", "Make invite link");
        if (!s) return;
        Object.assign(v, s);
      }
      const r = await api("POST", "/api/invites", v);
      linkDialog("Invite link", `Send this link to the person you invite. They choose a username and password, and set up their authenticator app.`, r.token);
    } else if (kind === "edit" && user) {
      const v = await accessDialog(`Rights of ${user.username}`, user, "Save");
      if (!v) return;
      if (v.role === "admin" && user.role !== "admin") {
        const s = await stepUpDialog(`Make ${esc(user.username)} an admin?`, "An admin can do everything. Confirm it's you.", "Make admin");
        if (!s) return;
        Object.assign(v, s);
      }
      await api("PATCH", `/api/users/${encodeURIComponent(id)}`, v);
      toast("Rights saved");
    } else if (kind === "menu" && user) {
      openMenu(el, [
        { icon: "key", label: "Reset sign-in", run: () => userAction("reset", el) },
        { icon: "close", label: "Remove", danger: true, run: () => userAction("remove", el) },
      ]);
      return;
    } else if (kind === "reset" && user) {
      const s = await stepUpDialog(`Reset sign-in for ${esc(user.username)}?`,
        "You get a link with which they set a new password and authenticator app. Their passkeys are removed and they are logged out once they use it.", "Make reset link");
      if (!s) return;
      const r = await api("POST", `/api/users/${encodeURIComponent(id)}/reset`, s);
      linkDialog("Reset link", `Send this link to ${esc(user.username)}.`, r.token);
    } else if (kind === "remove" && user) {
      if (!(await confirmDialog(`Remove ${user.username}?`, "They are logged out and can no longer sign in. The activity log keeps their name.", "Remove", true))) return;
      await api("DELETE", `/api/users/${encodeURIComponent(id)}`);
      toast("Person removed");
    } else if (kind === "withdraw") {
      await api("DELETE", `/api/invites/${encodeURIComponent(id)}`);
      toast("Link withdrawn");
    } else if (kind === "g-add") {
      const name = await promptDialog("Add group", "Name", "");
      if (!name) return;
      await api("POST", "/api/groups", { name });
      toast("Group added");
    } else if (kind === "g-rename") {
      const g = S.groups.find((x) => x.id === id);
      const name = g && (await promptDialog("Rename group", "Name", g.name));
      if (!name) return;
      await api("PATCH", `/api/groups/${encodeURIComponent(id)}`, { name });
    } else if (kind === "g-delete") {
      const g = S.groups.find((x) => x.id === id);
      if (!g || !(await confirmDialog(`Remove group ${g.name}?`, "Its instances stay, without a group. Rights given on this group are removed.", "Remove", true))) return;
      await api("DELETE", `/api/groups/${encodeURIComponent(id)}`);
      toast("Group removed");
    }
  } catch (err) {
    toast(err.message);
  }
  await loadInstances();
  await loadUsers();
  renderShell();
}

function moveDialog(inst) {
  return new Promise((resolve) => {
    const d = openDialog(`Move ${esc(inst.name)}`, `<div class="field"><label for="mg">Group</label>
      <select id="mg" class="select"><option value="">No group</option>${S.groups.map((g) => `<option value="${esc(g.id)}" ${inst.group === g.id ? "selected" : ""}>${esc(g.name)}</option>`).join("")}</select>
      <span class="hint">Users with rights on a group get them on its instances.</span></div>`,
      `<button class="btn plain" data-x="cancel">Cancel</button><button class="btn filled" data-x="ok">Move</button>`);
    const done = (v) => { closeDialog(); resolve(v); };
    d.actions.querySelector("[data-x=cancel]").onclick = () => done(null);
    d.el.querySelector("[data-close]").onclick = () => done(null);
    d.actions.querySelector("[data-x=ok]").onclick = () => done($("#mg").value);
  });
}

// ---- invite links (not signed in) ----------------------------------------------------

async function renderInvite(token) {
  if (S.me.logged_in) {
    app().innerHTML = onboardCard("inv-form", `
      <h2 style="margin:0 0 8px;font-size:24px;font-weight:400">Invite link</h2>
      <p class="muted">You are logged in as <b>${esc(S.me.user.username)}</b>. Log out first to use this link, or open it in a private window.</p>`,
      `<a class="btn plain" href="#/fleet">Back to the dashboard</a><div class="right"><button class="btn filled" type="button" id="inv-out">Log out</button></div>`);
    $("#inv-out").onclick = async () => { await api("POST", "/api/logout").catch(() => {}); await loadMe(); render(); };
    return;
  }
  let iv;
  try { iv = await api("POST", "/api/invite/check", { token }); }
  catch (err) {
    app().innerHTML = onboardCard("inv-form", `<h2 style="margin:0 0 8px;font-size:24px;font-weight:400">Link not valid</h2><p class="form-error">${esc(err.message)}</p>`,
      `<span></span><div class="right"><a class="btn filled" href="#/">Go to login</a></div>`);
    return;
  }
  const reset = iv.kind === "reset";
  const draw = (error = "") => {
    app().innerHTML = onboardCard("inv-form", `
      <h2 style="margin:0 0 8px;font-size:24px;font-weight:400">${reset ? "Set a new password" : "Join HassFleet"}</h2>
      <p class="muted" style="margin-top:0">${reset ? `For <b>${esc(iv.username)}</b>. Afterwards you set up your authenticator app again; your passkeys are removed.`
        : `${esc(iv.by)} invited you${iv.role === "admin" ? " as an <b>admin</b>" : ""}. Choose a username and password; next you set up an authenticator app.`}</p>
      ${error ? `<p class="form-error">${esc(error)}</p>` : ""}
      ${reset ? `<input type="text" autocomplete="username" value="${esc(iv.username)}" hidden>` : `<div class="field"><label for="iu">Username</label><input id="iu" autocomplete="username" maxlength="40" required></div>`}
      <div class="field"><label for="ip">Password</label><input id="ip" type="password" autocomplete="new-password" required><span class="hint">At least 10 characters.</span></div>
      <div class="field"><label for="ip2">Repeat password</label><input id="ip2" type="password" autocomplete="new-password" required></div>`,
      `<span class="muted" style="font-size:12px">Link expires ${esc(until(iv.expires))}</span><div class="right"><button class="btn filled" type="submit">Continue</button></div>`);
    ($("#iu") || $("#ip")).focus();
    $("#inv-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      if ($("#ip").value !== $("#ip2").value) return draw("The passwords do not match.");
      try {
        await api("POST", "/api/invite/accept", { token, username: reset ? "" : $("#iu").value.trim(), password: $("#ip").value });
        history.replaceState(null, "", location.pathname + "#/fleet");
        await loadMe();
        render();
      } catch (err) { draw(err.message); }
    });
  };
  draw();
}

// ---- WebAuthn: convert between JSON (base64url) and browser buffers -------------

function b64uToBuf(s) {
  const b = atob(s.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((s.length + 3) % 4));
  return Uint8Array.from(b, (c) => c.charCodeAt(0)).buffer;
}
function bufToB64u(buf) {
  return btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
function creationOptions(o) {
  return { ...o, challenge: b64uToBuf(o.challenge), user: { ...o.user, id: b64uToBuf(o.user.id) },
    excludeCredentials: (o.excludeCredentials || []).map((c) => ({ ...c, id: b64uToBuf(c.id) })) };
}
function requestOptions(o) {
  return { ...o, challenge: b64uToBuf(o.challenge), allowCredentials: (o.allowCredentials || []).map((c) => ({ ...c, id: b64uToBuf(c.id) })) };
}
function attestationJSON(c) {
  return { id: c.id, rawId: bufToB64u(c.rawId), type: c.type, authenticatorAttachment: c.authenticatorAttachment || undefined,
    clientExtensionResults: c.getClientExtensionResults(),
    response: { clientDataJSON: bufToB64u(c.response.clientDataJSON), attestationObject: bufToB64u(c.response.attestationObject),
      transports: c.response.getTransports ? c.response.getTransports() : [] } };
}
function assertionJSON(c) {
  return { id: c.id, rawId: bufToB64u(c.rawId), type: c.type, authenticatorAttachment: c.authenticatorAttachment || undefined,
    clientExtensionResults: c.getClientExtensionResults(),
    response: { clientDataJSON: bufToB64u(c.response.clientDataJSON), authenticatorData: bufToB64u(c.response.authenticatorData),
      signature: bufToB64u(c.response.signature), userHandle: c.response.userHandle ? bufToB64u(c.response.userHandle) : null } };
}

// ---- events ------------------------------------------------------------------------------

async function refreshAll(poll = false) {
  try {
    await loadInstances(poll);
    if (route() === "activity" || route() === "instance") S.events = await api("GET", "/api/events", undefined, poll);
    if (route() === "instance") await loadHistory(S.detailId, poll);
  } catch (_) { /* shown on next render */ }
  if (!S.me || !S.me.logged_in || !S.me.setup_done || $("#dialog")) return;
  if ($(".shell")) {
    $("#nav-main").innerHTML = navHtml();
    renderPage();
  } else {
    renderShell();
  }
}

document.addEventListener("click", (e) => {
  const u = e.target.closest("[data-u]");
  if (u && !u.closest(".popmenu")) { e.preventDefault(); e.stopPropagation(); userAction(u.dataset.u, u); return; }
  const sec = e.target.closest("[data-sec]");
  if (sec) { e.preventDefault(); securityAction(sec.dataset.sec, sec); }
});

document.addEventListener("click", async (e) => {
  const el = e.target.closest("[data-a]");
  if (!el || el.closest(".popmenu")) return;
  const a = el.dataset.a, id = el.dataset.id;
  const inst = id ? S.instances.find((i) => i.id === id) : null;
  if (a === "pick") {
    const set = S.pickedUpdates[id] || (S.pickedUpdates[id] = new Set());
    if (el.checked) set.delete(el.dataset.e); else set.add(el.dataset.e);
    return renderPage();
  }
  e.preventDefault();
  switch (a) {
    case "theme": {
      const order = ["auto", "light", "dark"];
      const next = order[(order.indexOf(getTheme()) + 1) % order.length];
      setTheme(next); toast(`Theme: ${THEME_LABEL[next]}`);
      break;
    }
    case "nav": S.navOpen = !S.navOpen; $(".shell")?.classList.toggle("open", S.navOpen); break;
    case "logout": await api("POST", "/api/logout").catch(() => {}); S.me.logged_in = false; render(); break;
    case "add": openAddWizard(); break;
    case "select": {
      if (e.target.closest("button, a, input")) break;
      // Two clicks on the same row within 450 ms open its page. A native
      // dblclick does not fire because the first click re-renders the row.
      const now = Date.now();
      if (S.lastClick && S.lastClick.id === id && now - S.lastClick.t < 450) {
        S.lastClick = null;
        location.hash = `#/instance/${encodeURIComponent(id)}`;
        break;
      }
      S.lastClick = { id, t: now };
      if (S.selected !== id) { S.selected = id; renderPage(); }
      break;
    }
    case "trend": {
      try { localStorage.setItem("hf-trend", el.dataset.range); } catch (_) { /* not saved */ }
      await loadHistory(S.detailId);
      renderPage();
      $(`[data-a=trend][data-range="${el.dataset.range}"]`)?.focus();
      break;
    }
    case "trend-table": S.trendTable = !S.trendTable; renderPage(); $("[data-a=trend-table]")?.focus(); break;
    case "backup-toggle": S.backupFirst = !S.backupFirst; renderPage(); break;
    case "whats-new": showWhatsNew(true); break;
    case "check-all": {
      toast("Looking for new versions on all instances…");
      const res = await Promise.all(S.instances.filter((i) => can(i, "update")).map((i) => api("POST", `/api/instances/${i.id}/refresh`).catch((err) => ({ name: i.name, check_note: err.message }))));
      // Name the instances and say why, grouped by reason.
      const why = new Map();
      for (const v of res) if (v.check_note) why.set(v.check_note, [...(why.get(v.check_note) || []), v.name]);
      const and = (a) => a.length > 1 ? a.slice(0, -1).join(", ") + " and " + a[a.length - 1] : a[0];
      toast(why.size ? "Checked. " + [...why].map(([note, names]) => `On ${and(names)}: ${note}.`).join(" ") : "Checked. New versions can take a minute to appear.");
      refreshAll();
      setTimeout(() => refreshAll(true), 50000);
      break;
    }
    case "refresh": {
      el.disabled = true; el.textContent = "Checking…";
      try {
        const v = await api("POST", `/api/instances/${id}/refresh`);
        toast(v.check_note ? "Checked, but " + v.check_note + "." : "Checked. New versions can take a minute to appear.");
      } catch (err) { toast(err.message); }
      refreshAll();
      setTimeout(() => refreshAll(true), 50000);
      break;
    }
    case "rekey": if (inst) openAddWizard(inst); break;
    case "repair": if (inst) repairDialog(inst, el.dataset.k, +el.dataset.n); break;
    case "token": e.preventDefault(); if (inst) tokenDialog(inst); break;
    case "restart": if (inst) restartDialog([inst]); break;
    case "restart-many": restartDialog(S.instances.filter((i) => can(i, "update"))); break;
    case "backup": if (inst) backupDialog([inst]); break;
    case "backup-many": backupDialog(S.instances.filter((i) => can(i, "update") && i.status && i.status.backup.available)); break;
    case "logs": if (inst) logDialog(inst); break;
    case "open-through": if (inst) openThrough(inst); break;
    case "open-close": {
      if (!inst || !(await confirmDialog(`Close ${inst.name} for everyone?`, "Everyone who has it open through HassFleet is disconnected right away. What they did not save there is lost.", "Close all", true))) break;
      try { await api("DELETE", `/api/instances/${id}/open`); toast("Closed"); } catch (err) { toast(err.message); }
      refreshAll();
      break;
    }
    case "open-toggle": {
      if (!inst) break;
      const on = !inst.open.on;
      if (on && !(await confirmDialog(`Open ${inst.name} through HassFleet?`, `Everyone who may manage ${esc(inst.name)} in HassFleet can then reach its Home Assistant from anywhere HassFleet can be reached. Home Assistant sees them come from the connector, so on the local network: users who may only log in locally can log in too.`, "Switch on"))) break;
      try { await api("PUT", `/api/instances/${id}/open`, { on }); toast(on ? "Switched on" : "Switched off"); } catch (err) { toast(err.message); }
      refreshAll();
      break;
    }
    case "copy-toggle": {
      if (!inst) break;
      const on = !inst.copy_backups;
      if (on && !(await confirmDialog(`Keep copies of ${inst.name}'s backups?`,
        `HassFleet copies each new backup of ${esc(inst.name)}, starting with the newest one now, and keeps ${keepText()}. A backup holds everything of that Home Assistant, including passwords: only people who may manage it can download the copies.${inst.copies_allowed ? "" : " " + esc(copiesHint(inst))}`, "Keep copies"))) break;
      try { await api("PUT", `/api/instances/${id}/copy-backups`, { on }); toast(on ? "Copies switched on" : "Copies switched off. The copies HassFleet has stay."); }
      catch (err) { toast(err.message); }
      refreshAll();
      break;
    }
    case "skip": {
      if (!inst || !inst.status) break;
      const ids = inst.status.updates.filter((u) => !u.can_install).map((u) => u.entity_id);
      const ok = await confirmDialog(`Skip ${ids.length === 1 ? "this update" : `${ids.length} updates`}?`,
        `Home Assistant hides ${ids.length === 1 ? "this version" : "these versions"} until a newer one comes out. You can still install ${ids.length === 1 ? "it" : "them"} on the device itself.`, "Skip");
      if (!ok) break;
      try { await api("POST", `/api/instances/${id}/skip`, { entity_ids: ids }); toast("Skipped. They come back when a newer version is out."); }
      catch (err) { toast(err.message); }
      refreshAll();
      break;
    }
    case "install": {
      if (!inst || !inst.status) break;
      const unpicked = S.pickedUpdates[id] || new Set();
      const ids = inst.status.updates.filter((u) => u.can_install && !u.in_progress && !unpicked.has(u.entity_id)).map((u) => u.entity_id);
      const names = inst.status.updates.filter((u) => ids.includes(u.entity_id)).map((u) => esc(u.title)).join(", ");
      const reboot = inst.status.updates.some((u) => ids.includes(u.entity_id) && (u.kind === "os" || u.kind === "core"));
      const ok = await confirmDialog(`Update ${inst.name}?`,
        `${names}.${S.backupFirst ? " A backup is made first where possible." : ""}${reboot ? " Home Assistant restarts during this update." : ""}`, "Update");
      if (!ok) break;
      try { await api("POST", `/api/instances/${id}/install`, { entity_ids: ids, backup: S.backupFirst }); toast(`Updating ${inst.name}…`); }
      catch (err) { toast(err.message); }
      refreshAll();
      break;
    }
    case "row-menu": {
      if (!inst) break;
      S.selected = id;
      const items = [
        { icon: "info", label: "Details", run: () => { location.hash = `#/instance/${encodeURIComponent(id)}`; } },
      ];
      if (haURL(inst)) items.push({ icon: "open", label: "Open Home Assistant", run: () => openHA(inst) });
      else if (!canOpenThrough(inst) && can(inst, "manage")) items.push({ icon: "open", label: "Open Home Assistant…", run: () => addressDialog(inst) });
      if (canOpenThrough(inst)) items.push({ icon: "open", label: "Open through HassFleet", run: () => openThrough(inst) });
      if (problems(inst)) items.push({ icon: "wrench", label: `Repairs (${problems(inst)})`, run: () => { location.hash = `#/instance/${encodeURIComponent(id)}`; } });
      if (canRestartNow(inst)) items.push({ icon: "restart", label: "Restart…", run: () => restartDialog([inst]) });
      if (canBackupNow(inst)) items.push({ icon: "backup", label: "Back up now…", run: () => backupDialog([inst]) });
      if (can(inst, "update")) items.push({ icon: "refresh", label: "Check now", run: async () => { await api("POST", `/api/instances/${id}/refresh`).catch((err) => toast(err.message)); refreshAll(); } });
      if (can(inst, "manage")) items.push({ icon: "pencil", label: "Rename", run: async () => {
        const name = await promptDialog("Rename instance", "Name", inst.name);
        if (name !== null) { await api("PATCH", `/api/instances/${id}`, { name }).catch((err) => toast(err.message)); refreshAll(); }
      } });
      if (can(inst, "manage")) items.push({ icon: "link", label: "Home Assistant address", run: () => addressDialog(inst) });
      if (inst.mode === "direct" && can(inst, "manage")) items.push({ icon: "key", label: "Access token", run: () => tokenDialog(inst) });
      if (isAdmin() && S.groups.length) items.push({ icon: "folder", label: "Move to group", run: async () => {
        const group = await moveDialog(inst);
        if (group !== null) { await api("PATCH", `/api/instances/${id}`, { group }).catch((err) => toast(err.message)); refreshAll(); }
      } });
      if (inst.mode !== "direct" && can(inst, "manage")) items.push({ icon: "lan", label: "New connection key", run: () => openAddWizard(inst) });
      if (can(inst, "manage")) items.push({ icon: "close", label: "Remove", danger: true, run: async () => {
        const n = (inst.copies || []).length;
        const ok = await confirmDialog(`Remove ${inst.name}?`, `HassFleet stops watching this instance and its connector is disconnected. You can add it again later with a new key.${n ? ` The ${n} backup cop${n === 1 ? "y" : "ies"} in HassFleet are deleted; download them first if you want to keep them.` : ""}`, "Remove", true);
        if (ok) { await api("DELETE", `/api/instances/${id}`).catch((err) => toast(err.message)); refreshAll(); }
      } });
      // Re-rendering replaces the button, so anchor the menu to the new one.
      renderPage();
      const anchor = document.querySelector(`[data-a="row-menu"][data-id="${CSS.escape(id)}"]`) || el;
      openMenu(anchor, items);
      break;
    }
  }
});

document.addEventListener("input", (e) => {
  if (e.target.id === "fleet-search") {
    S.filter = e.target.value;
    const pos = e.target.selectionStart;
    renderPage();
    const s = $("#fleet-search");
    s.focus(); s.setSelectionRange(pos, pos);
  }
});

document.addEventListener("submit", async (e) => {
  if (e.target.id === "nt-form") {
    e.preventDefault();
    try { await saveNotify(); renderPage(); } catch (err) { toast(err.message); }
  }
  if (e.target.id === "set-form") {
    e.preventDefault();
    try {
      await api("PUT", "/api/settings", { public_address: $("#pa").value, poll_seconds: +$("#ps").value, backup_days: +$("#bd").value, keep_copies: S.settings.keep_copies });
      S.settings = await api("GET", "/api/settings");
      toast("Settings saved");
    } catch (err) { toast(err.message); }
  }
  if (e.target.id === "od-form") {
    e.preventDefault();
    try {
      const r = await api("PUT", "/api/settings/open", { domain: $("#od").value });
      S.settings = await api("GET", "/api/settings");
      await loadInstances();
      renderPage();
      toast(r.domain ? "Saved. Test shows whether the domain leads here." : "Saved");
    } catch (err) { toast(err.message); }
  }
  if (e.target.id === "bk-form") {
    e.preventDefault();
    const s = S.settings;
    const keep = +$("#kc").value;
    const drop = S.instances.reduce((n, i) => n + copiesDropped(i.copies || [], keep), 0);
    if (drop && !(await confirmDialog("Remove older copies?", `Keeping ${keep} per instance removes ${drop} older cop${drop === 1 ? "y" : "ies"} now.`, "Remove", true))) return;
    try {
      await api("PUT", "/api/settings", { public_address: s.public_address, poll_seconds: s.poll_seconds, backup_days: s.backup_days, keep_copies: keep });
      S.settings = await api("GET", "/api/settings");
      await loadInstances();
      toast("Settings saved");
      renderPage();
    } catch (err) { toast(err.message); }
  }
  if (e.target.id === "sb-form") {
    e.preventDefault();
    const pw = $("#sbp").value;
    if (pw !== $("#sbp2").value) { toast("The passwords do not match."); return; }
    try {
      if (!(await downloadSelfBackup(pw))) return;
      S.settings = await api("GET", "/api/settings");
      renderPage();
      toast("Downloaded. Keep the file and its password somewhere else than on this machine.");
    } catch (err) { toast(err.message); }
  }
  if (e.target.id === "pw-form") {
    e.preventDefault();
    try {
      await api("POST", "/api/password", { current: $("#pc").value, code: $("#pk").value.trim(), new: $("#pn").value });
      toast("Password changed");
      $("#pc").value = ""; $("#pk").value = ""; $("#pn").value = "";
    } catch (err) { toast(err.message); }
  }
});

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && $("#dialog")) $("#dialog [data-close]")?.click();
});

window.addEventListener("hashchange", async () => {
  S.navOpen = false;
  if (route() === "invite" || (S.me && !S.me.logged_in)) return render();
  await loadRouteData();
  if (S.me && S.me.logged_in && S.me.setup_done) renderShell();
});

document.addEventListener("input", (e) => {
  if (e.target.closest("#nt-form")) S.notifyDraft = readNotifyForm();
});
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-nt]");
  if (b && b.dataset.nt === "weekly") sendWeekly();
  else if (b) testNotify(b.dataset.nt === "test-ha" ? "ha" : "mail");
});
document.addEventListener("change", (e) => {
  if (e.target.closest("#nt-form")) {
    S.notifyDraft = readNotifyForm();
    if (e.target.id === "nhi") {
      S.notifyDraft.ha_service = "";
      if (e.target.value) loadNotifyServices(e.target.value); else renderPage();
    }
    if (["nha", "nml", "nwk"].includes(e.target.id)) renderPage();
  }
  if (e.target.name === "theme") setTheme(e.target.value);
});

// Keep the fleet fresh while the page is open.
// Every 15 seconds, or every 3 while an instance restarts or backs up.
let lastPoll = Date.now();
setInterval(() => {
  if (document.hidden || !S.me || !S.me.logged_in || !S.me.setup_done) return;
  if ($("#dialog") || $(".popmenu") || $(".plot.on") || document.activeElement?.closest("form")) return;
  if (Date.now() - lastPoll < 15000 && !S.instances.some((i) => i.restarting || i.backing_up || i.copying)) return;
  lastPoll = Date.now();
  refreshAll(true);
}, 3000);

(async function boot() {
  try {
    await loadMe();
    if (S.me.logged_in && S.me.setup_done) {
      await loadInstances();
      await loadRouteData();
    }
    render();
    if (S.me.logged_in && S.me.setup_done) showWhatsNew();
  } catch (err) {
    app().innerHTML = `<div class="boot">Cannot reach HassFleet: ${esc(err.message)}</div>`;
  }
})();
