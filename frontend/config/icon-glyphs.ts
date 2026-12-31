// Packdee's original 24-unit UI glyphs. Outlines use rounded joins,
// consistent visual weight and currentColor, not a second font.
const patterns = {
  dashboard: 'M4 5.5A1.5 1.5 0 0 1 5.5 4H10v7H4z M14 4h4.5A1.5 1.5 0 0 1 20 5.5V8h-6z M4 15h6v5H5.5A1.5 1.5 0 0 1 4 18.5z M14 12h6v6.5a1.5 1.5 0 0 1-1.5 1.5H14z',
  chat: 'M7 17.5 3.5 20V7A3 3 0 0 1 6.5 4h10A3 3 0 0 1 19.5 7v7a3.5 3.5 0 0 1-3.5 3.5H7z M8 9h7 M8 13h5 M21 9.5v8a3 3 0 0 1-3 3h-5',
  receipt: 'M6 3.5h12A1.5 1.5 0 0 1 19.5 5v15.5L16 18l-4 2.5L8 18l-3.5 2.5V5A1.5 1.5 0 0 1 6 3.5z M8 8h8 M8 12h8 M8 16h4',
  pos: 'M5 14.5h14l2 4H3z M3 18.5v2h18v-2 M6.5 14.5V6h11v8.5 M8.5 8.5h7v3h-7z M17.5 4h2.5v4 M8 17h2',
  box: 'M12 3 21 7.5v9L12 21l-9-4.5v-9z M3 7.5l9 4.5 9-4.5 M12 12v9 M7.5 5.25l9 4.5 M16.5 9.75v3.5',
  warehouse: 'M3 10 12 3.5 21 10v10H3z M7 20V11h10v9 M7 14h10 M7 17h10',
  list: 'M5 5.5h14A1.5 1.5 0 0 1 20.5 7v10A1.5 1.5 0 0 1 19 18.5H5A1.5 1.5 0 0 1 3.5 17V7A1.5 1.5 0 0 1 5 5.5z M7 9h1 M11 9h6 M7 12h1 M11 12h6 M7 15h1 M11 15h4',
  people: 'M8.5 11a3.25 3.25 0 1 0 0-6.5 3.25 3.25 0 0 0 0 6.5z M2.8 19v-1a5.7 5.7 0 0 1 11.4 0v1z M15.5 5.1a3 3 0 0 1 .2 5.8 M16.7 13.5a4.8 4.8 0 0 1 4.5 4.8v.7h-4.5',
  user: 'M12 11.2a3.7 3.7 0 1 0 0-7.4 3.7 3.7 0 0 0 0 7.4z M5 20v-1.5a7 7 0 0 1 14 0V20z',
  wallet: 'M20 8V5.5H6A2.5 2.5 0 0 0 3.5 8v10A2.5 2.5 0 0 0 6 20.5h14v-5 M3.5 8h16.8a1.2 1.2 0 0 1 1.2 1.2v5.1a1.2 1.2 0 0 1-1.2 1.2H16a3.75 3.75 0 0 1 0-7.5 M17 11.7h.1',
  globe: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z M3.5 9h17 M3.5 15h17 M12 3c-2.8 3-4 6-4 9s1.2 6 4 9c2.8-3 4-6 4-9s-1.2-6-4-9z',
  message: 'M5 4.5h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-8l-5 3v-3H5a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2z M7 9h10 M7 13h7',
  bolt: 'M13.5 2.8 5 13h6l-.5 8.2L19 10.5h-6z',
  menu: 'M4 6h16 M4 12h12 M4 18h16',
  bell: 'M5 17h14l-1.8-3.3V9a5.2 5.2 0 0 0-10.4 0v4.7z M10 20.1a2.2 2.2 0 0 0 4 0 M12 3v.8',
  cog: 'M12 8.6a3.4 3.4 0 1 0 0 6.8 3.4 3.4 0 0 0 0-6.8z M10 3.5h4l.7 2.5 1.3.8 2.5-.7 2 3.4-1.8 2v1.1l1.8 2-2 3.4-2.5-.7-1.3.8-.7 2.5h-4L9.3 18 8 17.2l-2.5.7-2-3.4 1.8-2v-1.1l-1.8-2 2-3.4 2.5.7L9.3 6z',
  search: 'M10.5 4.5a6 6 0 1 0 0 12 6 6 0 0 0 0-12z M15 15l4.8 4.8',
  close: 'M6 6l12 12 M18 6 6 18',
  check: 'M4.5 12.5 9.7 18l10-11',
  checked: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M7.8 12.4l2.7 2.7 5.7-6',
  next: 'm9 5.8 6.2 6.2L9 18.2',
  previous: 'm15 5.8-6.2 6.2 6.2 6.2',
  down: 'm5.8 9 6.2 6.2L18.2 9',
  up: 'm5.8 15 6.2-6.2 6.2 6.2',
  back: 'M19.5 12h-15 M10.5 6l-6 6 6 6',
  forward: 'M4.5 12h15 M13.5 6l6 6-6 6',
  plus: 'M12 5v14 M5 12h14',
  minus: 'M5 12h14',
  circlePlus: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M12 8v8 M8 12h8',
  circleMinus: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M8 12h8',
  robotOff: 'M3.5 3.5l17 17 M5.5 7H5A2 2 0 0 0 3 9v9a2 2 0 0 0 2 2h12 M10 7h8.5A2.5 2.5 0 0 1 21 9.5V16 M12 3v4 M16 12h.1',
  history: 'M3.5 12a8.5 8.5 0 1 1 2.4 6 M3.5 6.5V12H9 M12 7.5V12l3.5 2.2',
  playCircle: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M10 8.5l6 3.5-6 3.5z',

  copy: 'M8 8h11a1.5 1.5 0 0 1 1.5 1.5V19a1.5 1.5 0 0 1-1.5 1.5H9A1.5 1.5 0 0 1 7.5 19V9.5A1.5 1.5 0 0 1 9 8 M4 16V5.5A1.5 1.5 0 0 1 5.5 4H16',
  refresh: 'M19.5 10A7.7 7.7 0 1 0 18 17.4 M19.5 4.5V10H14',
  clock: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M12 7.2v5l3.3 2',
  linkout: 'M13 4h7v7 M20 4l-9 9 M10 5H5a1.5 1.5 0 0 0-1.5 1.5V19A1.5 1.5 0 0 0 5 20.5h12.5A1.5 1.5 0 0 0 19 19v-5',
  trash: 'M4 6.5h16 M9 6.5V4h6v2.5 M6 6.5l1 13.5h10l1-13.5 M10 10v7 M14 10v7',
  truck: 'M3 5.5h12v12H3z M15 9h3.5l3 4v4.5H15 M15 13h6 M7.5 17.5a1.9 1.9 0 1 0 0 3.8 1.9 1.9 0 0 0 0-3.8z M18 17.5a1.9 1.9 0 1 0 0 3.8 1.9 1.9 0 0 0 0-3.8z',
  pause: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M10 8v8 M14 8v8',
  eye: 'M2.5 12S6 5.8 12 5.8 21.5 12 21.5 12 18 18.2 12 18.2 2.5 12 2.5 12z M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z',
  eyeOff: 'M3.5 3.5l17 17 M6.5 7.5C4 9 2.5 12 2.5 12s3.5 6.2 9.5 6.2c1.4 0 2.8-.4 4-1 M10.5 6c.5-.1 1-.2 1.5-.2 6 0 9.5 6.2 9.5 6.2s-.9 1.6-2.5 3',
  ad: 'M3.5 10v5h4l3.5 5v-5l8-4V4l-11 6z M19 7l2.5-1 M19 11l2.5 1',
  alert: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M12 7.6v5.5 M12 16.6h.01',
  info: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M12 8h.01 M12 11v5.5 M10.4 16.5h3.2',
  robot: 'M5.5 7h13A2.5 2.5 0 0 1 21 9.5v8A2.5 2.5 0 0 1 18.5 20h-13A2.5 2.5 0 0 1 3 17.5v-8A2.5 2.5 0 0 1 5.5 7z M12 3v4 M8 12h.1 M16 12h.1 M8 16h8',
  cart: 'M3 4h2l2.5 12H18l2.5-8.5H6 M9 19.5h.01 M17 19.5h.01 M10 10.5l2 2.1 4-4',
  trend: 'M4 18.5h16 M5.5 15.5l5-5 3 3 5-6 M14.5 7.5h4.5V12',
  target: 'M12 3.5a8.5 8.5 0 1 0 8.5 8.5 M12 7a5 5 0 1 0 5 5 M12 12l8-8 M16.5 4H20v3.5',
  storefront: 'M4 10 6.2 4h11.6l2.2 6 M4 10v2a3 3 0 0 0 5 2.2A3 3 0 0 0 15 14a3 3 0 0 0 5-2v-2 M5.5 15v5h13v-5 M10 20v-4h4v4',
  shield: 'M12 3.5 20 6v6c0 3.7-3 6.5-8 9-5-2.5-8-5.3-8-9V6z M8.3 12.5l2.4 2.5 5-5',
  edit: 'M4.5 19.5 6 14l10-10 4 4-10 10z M14 6l4 4 M4.5 20h15',
  pin: 'M12 21s7-6.7 7-11.2a7 7 0 1 0-14 0C5 14.3 12 21 12 21z M12 7.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z',
  filter: 'M4 5.5h16 M7 12h10 M10 18.5h4',
  printer: 'M7 8.5V3.5h10v5 M5 8.5h14A2 2 0 0 1 21 10.5v6h-4 M7 16.5H3v-6A2 2 0 0 1 5 8.5z M7 14h10v6.5H7z M17 11.2h.01',
  phone: 'M5 3.5h4l1.5 5L8 10c1.8 3.3 3 4.5 6 6l1.5-2.5 5 1.5v4c0 1-1 1.5-2 1.5A16 16 0 0 1 3.5 5.5c0-1.2.5-2 1.5-2z',
  download: 'M12 3.5v12 M7 10.5l5 5 5-5 M4 16.5V20h16v-3.5',
  upload: 'M12 15.5v-12 M7 8.5l5-5 5 5 M4 16.5V20h16v-3.5',
  calendar: 'M5.5 5H18.5A1.5 1.5 0 0 1 20 6.5V19A1.5 1.5 0 0 1 18.5 20.5h-13A1.5 1.5 0 0 1 4 19V6.5A1.5 1.5 0 0 1 5.5 5z M8 3v4 M16 3v4 M4 10h16 M8 14h2 M14 14h2 M8 17h2',
  more: 'M6 12h.01 M12 12h.01 M18 12h.01',
  dotsVertical: 'M12 6h.01 M12 12h.01 M12 18h.01',
  logout: 'M10 4H5.5A1.5 1.5 0 0 0 4 5.5v13A1.5 1.5 0 0 0 5.5 20H10 M9 12h11 M15 7l5 5-5 5',
  image: 'M5 4.5h14A1.5 1.5 0 0 1 20.5 6v12A1.5 1.5 0 0 1 19 19.5H5A1.5 1.5 0 0 1 3.5 18V6A1.5 1.5 0 0 1 5 4.5z M8 9a1.7 1.7 0 1 0 0-3.4 M4 17l5.5-5.5L13 15l3-3 4 4',
  camera: 'M6 6.5h3l1.5-2h3l1.5 2h3A2 2 0 0 1 20 8.5v10H4v-10A2 2 0 0 1 6 6.5z M12 10a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z',
  paperclip: 'M8 13.5l5-5a2 2 0 0 1 2.8 2.8l-6.4 6.4a3.5 3.5 0 0 1-5-5l8-8A5 5 0 0 1 19.5 12l-8.2 8.2',
  send: 'M3 4.5 21 12 3 19.5l3-7.5z M6 12h8',
  star: 'M12 3.5l2.7 5.6 6.2.9-4.5 4.4 1.1 6.1-5.5-2.9-5.5 2.9 1.1-6.1L3 10l6.2-.9z',
  hourglass: 'M6 3.5h12 M6 20.5h12 M7 3.5v3c0 2.5 2.5 4 5 5.5-2.5 1.5-5 3-5 5.5v3 M17 3.5v3c0 2.5-2.5 4-5 5.5 2.5 1.5 5 3 5 5.5v3',
  arrowUp: 'M12 20V4.5 M6 10.5l6-6 6 6',
  arrowDown: 'M12 4v15.5 M6 13.5l6 6 6-6',
  revenue: 'M4 19h16 M6 16v-4h3v4 M11 16V8h3v8 M16 16V5h3v11',
  transfer: 'M4 8h15 M15 4l4 4-4 4 M20 16H5 M9 12l-4 4 4 4',
  return: 'M20 19v-4a5 5 0 0 0-5-5H4 M9 5l-5 5 5 5',
  creditCard: 'M5 5.5h14A1.5 1.5 0 0 1 20.5 7v10A1.5 1.5 0 0 1 19 18.5H5A1.5 1.5 0 0 1 3.5 17V7A1.5 1.5 0 0 1 5 5.5z M3.5 10h17 M7 15h4',
  money: 'M4 6h16v12H4z M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z M7 12h.1 M17 12h.1',
  checkBox: 'M5 5h14v14H5z M8 12l2.5 2.5L16 9',
  boxEmpty: 'M5 5h14v14H5z',
  error: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M8.7 8.7l6.6 6.6 M15.3 8.7l-6.6 6.6',
  lock: 'M6 10h12a1 1 0 0 1 1 1v9H5v-9a1 1 0 0 1 1-1z M8 10V7a4 4 0 1 1 8 0v3 M12 14v2.5',
  sliders: 'M5 4v16 M12 4v16 M19 4v16 M2.5 9h5 M9.5 15h5 M16.5 8h5',
  home: 'M3.5 11 12 3.5l8.5 7.5 M5.5 10v10h5v-6h3v6h5V10',
  play: 'M8 5.5 19 12 8 18.5z',
  barcode: 'M4 6v12 M7 6v12 M10 6v12 M14 6v12 M17 6v12 M20 6v12',
  video: 'M4 6h11v12H4z M15 10l5-3v10l-5-3',
  videoCheck: 'M4 6h11v12H4z M15 10l5-3v10l-5-3 M6.5 12l2 2 4-4',
  octagon: 'M8 3h8l5 5v8l-5 5H8l-5-5V8z M12 7.5v5.7 M12 16.5h.01',
  gender: 'M9 4.5a4 4 0 1 0 0 8 4 4 0 0 0 0-8z M9 12.5v7 M6 16h6 M15.5 10a3.5 3.5 0 1 0 .1 7 M17.8 10.5 21 7 M17 7h4v4',
  genderMale: 'M10 8a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M14 10l6-6 M15 4h5v5',
  genderFemale: 'M12 3.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M12 14.5V21 M8.5 18h7',
  recentUser: 'M9 3.5a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4z M3.5 19v-1.4A5.5 5.5 0 0 1 10 12 M17 12.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9z M17 14.5V17l1.5 1',
  downTrend: 'M4 5.5h16 M5.5 8.5l5 5 3-3 5 6 M14.5 16.5h4.5V12',
  cursor: 'M6 4v15l4-5 3 6 2.5-1.2-3-6.1 6.5-.7z M19 5v2 M17 6h4',
  save: 'M4.5 4h12l3 3v13h-15z M8 4v6h8V4 M8 20v-6h8v6',
  badge: 'M12 3.5l2.4 2.1 3.1-.3.8 3 2.7 1.6-1.3 2.9 1.3 2.9-2.7 1.6-.8 3-3.1-.3-2.4 2.1-2.4-2.1-3.1.3-.8-3L3 15.7l1.3-2.9L3 9.9l2.7-1.6.8-3 3.1.3z M8.5 12.5l2 2 5-5',
  flag: 'M5 20.5V4.5 M5 5h6l2 2h6v10h-6l-2-2H5',
  news: 'M4 5.5h13v14H4z M17 9h3v9a1.5 1.5 0 0 1-1.5 1.5 M7 9h7 M7 12h3v4H7z M12 12h2 M12 16h2',
  disconnected: 'M5 4h5v5H5z M14 15h5v5h-5z M12 6h7v5 M5 13v6h5 M3 3l18 18',
  table: 'M4 4.5h16v15H4z M4 9h16 M4 14h16 M10 9v10.5 M15 9v10.5',
  zoom: 'M10 4.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M14.5 14.5l5 5 M10 7.2v5.6 M7.2 10h5.6',
  volume: 'M4 9h4l5-4v14l-5-4H4z M16 9a4 4 0 0 1 0 6 M18.5 6.5a7.5 7.5 0 0 1 0 11',
  mute: 'M4 9h4l5-4v14l-5-4H4z M16 9l4 6 M20 9l-4 6',
  flask: 'M9 3.5h6 M10 3.5v6L4.5 18a1.8 1.8 0 0 0 1.5 2.5h12a1.8 1.8 0 0 0 1.5-2.5L14 9.5v-6 M7.5 15h9',
  chain: 'M10 8l3.8-3.8a4 4 0 0 1 5.7 5.7L15.8 14 M14 16l-3.8 3.8a4 4 0 0 1-5.7-5.7L8.2 10 M9 15l6-6',
  brokenChain: 'M8 8l2-2a4 4 0 0 1 5-1 M18 9a4 4 0 0 1-1 5l-2 2 M9 19a4 4 0 0 1-5-5l2-2 M3.5 3.5l17 17',
  mic: 'M9 4.5a3 3 0 0 1 6 0V12a3 3 0 0 1-6 0z M6 11.5v.5a6 6 0 0 0 12 0v-.5 M12 18v3 M8.5 21h7',
  tag: 'M4 4h8l8 8-8 8-8-8z M8.2 8.2h.01',
  heart: 'M12 20 4.5 12.5A4.7 4.7 0 0 1 11.2 6l.8.8.8-.8a4.7 4.7 0 0 1 6.7 6.5z',
  device: 'M7 3.5h10a1.5 1.5 0 0 1 1.5 1.5v14a1.5 1.5 0 0 1-1.5 1.5H7A1.5 1.5 0 0 1 5.5 19V5A1.5 1.5 0 0 1 7 3.5z M10.5 17.5h3',
  percent: 'M6 18 18 6 M7.5 4.5a3 3 0 1 0 0 6 3 3 0 0 0 0-6z M16.5 13.5a3 3 0 1 0 0 6 3 3 0 0 0 0-6z',
  bulb: 'M8.5 16v-1.3A6 6 0 1 1 15.5 14.7V16z M9 19h6 M10.5 21h3',
  trophy: 'M8 4h8v7a4 4 0 0 1-8 0z M8 6H4v2a4 4 0 0 0 4 4 M16 6h4v2a4 4 0 0 1-4 4 M12 15v5 M8 20h8',
  expand: 'M4 10V4h6 M14 4h6v6 M20 14v6h-6 M10 20H4v-6',
  wrench: 'M21 6l-4 4-3-3 4-4a6 6 0 0 0-7.2 7.5L4 17.3a2 2 0 0 0 2.8 2.8l6.6-6.6A6 6 0 0 0 21 6z',
  userPlus: 'M9 10.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z M3 19v-1a6 6 0 0 1 12 0v1 M18 9v7 M14.5 12.5h7',
  userCheck: 'M9 10.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z M3 19v-1a6 6 0 0 1 12 0v1 M15 12l2 2 4-4',
  boxCheck: 'M12 3 21 7.5v9L12 21l-9-4.5v-9z M3 7.5l9 4.5 9-4.5 M12 12v3 M8.5 17l2.5 2.5 5-5',
  boxPlus: 'M12 3 21 7.5v9L12 21l-9-4.5v-9z M3 7.5l9 4.5 9-4.5 M12 12v8 M9 16h6',
  clipboard: 'M8 5H5v15h14V5h-3 M9 3.5h6v4H9z M8 12h8 M8 16h6',
  book: 'M12 6C9 4 6.5 4 3.5 5v14c3-.7 6.5-.5 8.5 1.5 2-2 5.5-2.2 8.5-1.5V5C17.5 4 15 4 12 6z M12 6v14.5',
  calculator: 'M6 3.5h12v17H6z M8.5 6h7v4h-7z M9 13.5h.01 M15 13.5h.01 M9 17h.01 M15 17h.01',
  qr: 'M4 4h6v6H4z M14 4h6v6h-6z M4 14h6v6H4z M14 14h2v2h4 M14 20h4v-2 M20 14v1 M20 20h.01',
  key: 'M8.5 4a4.5 4.5 0 1 0 4.3 5.9l7.7 7.7V21h-3v-3h-3v-3l-4-4 M8.5 8.5h.01',
  layers: 'M12 3.5 3 8l9 4.5L21 8z M3 12l9 4.5 9-4.5 M3 16l9 4.5 9-4.5',
  bank: 'M3 9 12 3l9 6z M5 11v7 M10 11v7 M14 11v7 M19 11v7 M3 20h18',
  stop: 'M6 6h12v12H6z',
  gift: 'M3.5 8h17v4h-17z M5 12v8h14v-8 M12 8v12 M12 8C6 8 6 3 9 4s3 4 3 4c6 0 6-5 3-4s-3 4-3 4',
  question: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z M9.5 9a2.6 2.6 0 1 1 4.4 1.9C12.5 12 12 12.4 12 14 M12 16.7h.01',
  laptop: 'M5 5h14v12H5z M3 17h18l1 2.5H2z',
  sun: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z M12 3v2 M12 19v2 M3 12h2 M19 12h2 M5.5 5.5 7 7 M17 17l1.5 1.5 M5.5 18.5 7 17 M17 7l1.5-1.5',
  moon: 'M18.5 16A8 8 0 0 1 8 5.5a8.2 8.2 0 1 0 10.5 10.5z',
  swipe: 'M4 8h16 M14 3l6 5-6 5 M20 17H4 M10 12l-6 5 6 5',
} as const
export const packdeeGlyphs: Record<string,string> = Object.create(null)
function use(glyph: keyof typeof patterns, ...names:string[]) { for (const name of names) packdeeGlyphs['mdi-'+name]=patterns[glyph] }
use('dashboard','view-dashboard-outline','view-dashboard','view-grid-outline','view-grid')
use('chat','forum-outline','forum','chat-outline','chat-processing-outline','chat','chat-processing','chat-bubble-outline')
use('receipt','receipt-text-outline','receipt-text','receipt','file-document-outline')
use('pos','cash-register')
use('box','package-variant-closed','package-variant','package','cube-outline','archive-outline')
use('warehouse','warehouse')
use('list','view-list-outline','view-list','format-list-bulleted','clipboard-list-outline')
use('people','account-group-outline','account-group','account-multiple-outline','account-multiple')
use('user','account-outline','account','account-circle-outline','account-circle')
use('wallet','wallet-outline','wallet')
use('globe','web','web-box')
use('message','message-text-outline','message-text','message-outline','message')
use('bolt','lightning-bolt-outline','lightning-bolt','flash')
use('menu','menu')
use('bell','bell-outline','bell','bell-ring-outline','bell-ring')
use('cog','cog-outline','cog')
use('search','magnify')
use('close','close')
use('check','check')
use('checked','check-circle','check-circle-outline','checkbox-marked-circle-outline')
use('next','chevron-right','menu-right')
use('previous','chevron-left')
use('down','chevron-down','menu-down')
use('up','chevron-up','menu-up')
use('back','arrow-left','arrow-left-circle-outline')
use('forward','arrow-right','arrow-right-circle-outline')
use('plus','plus')
use('circlePlus','plus-circle-outline','plus-circle')
use('minus','minus')
use('circleMinus','minus-circle-outline','minus-circle')
use('copy','content-copy')
use('refresh','refresh','cached','refresh-circle')
use('clock','clock-outline','clock','clock-time-four-outline')
use('history','history')
use('linkout','open-in-new','arrow-top-right')
use('trash','delete-outline','delete','trash-can-outline')
use('truck','truck-outline','truck','truck-fast-outline','truck-fast','truck-delivery-outline')
use('pause','pause-circle-outline','pause-circle','pause')
use('eye','eye-outline','eye')
use('eyeOff','eye-off-outline','eye-off')
use('ad','bullhorn-outline','bullhorn','advertisements','bullhorn-variant-outline')
use('alert','alert-circle-outline','alert-circle','alert-outline','alert')
use('info','information-outline','information')
use('robot','robot-outline','robot-happy-outline','robot')
use('robotOff','robot-off-outline','robot-off')
use('cart','cart-check','cart-outline','cart','cart-plus')
use('trend','chart-line','trending-up','chart-timeline-variant-shimmer','rocket-launch','rocket-launch-outline')
use('target','target','target-variant','bullseye-arrow','crosshairs-gps')
use('storefront','storefront','storefront-outline','store-outline')
use('shield','shield-check','shield-check-outline','shield-lock-outline')
use('edit','pencil-outline','pencil','square-edit-outline')
use('pin','map-marker-outline','map-marker')
use('filter','filter-variant','filter-outline','filter')
use('printer','printer','printer-outline')
use('phone','phone-outline','phone')
use('download','download','download-outline')
use('upload','upload','upload-outline','cloud-upload','cloud-upload-outline')
use('calendar','calendar','calendar-range','calendar-outline','calendar-clock')
use('more','dots-horizontal','dots-horizontal-circle-outline')
use('dotsVertical','dots-vertical')
use('logout','logout','logout-variant')
use('image','image-outline','image','image-multiple-outline')
use('camera','camera','camera-outline')
use('paperclip','paperclip','attachment')
use('send','send','send-outline')
use('star','star','star-outline','star-face')
use('hourglass','timer-sand','timer-outline')
use('arrowUp','arrow-up','arrow-up-bold')
use('arrowDown','arrow-down','arrow-down-bold')
use('revenue','chart-bar','chart-box-outline','chart-box','chart-areaspline')
use('transfer','swap-horizontal','swap-horizontal-bold','swap-vertical')
use('return','undo','undo-variant','keyboard-return','backup-restore')
use('creditCard','credit-card-outline','credit-card')
use('money','cash','cash-multiple','cash-check','cash-fast')
use('checkBox','checkbox-marked','checkbox-marked-outline')
use('boxEmpty','checkbox-blank-outline')
use('error','close-circle','close-circle-outline')
use('lock','lock-outline','lock')
use('sliders','tune','tune-variant','tune-vertical')
use('home','home-outline','home')
use('play','play','play-outline')
use('playCircle','play-circle-outline','play-circle')
use('barcode','barcode','barcode-scan')

use('video','video-vintage','video-outline','video')
use('videoCheck','video-check')
use('octagon','alert-octagon','alert-octagon-outline','alert-decagram','fire-alert')
use('gender','gender-male-female')
use('genderMale','gender-male')
use('genderFemale','gender-female')
use('recentUser','account-clock-outline')
use('downTrend','trending-down')
use('cursor','cursor-default-click','gesture-tap')
use('save','content-save-outline','content-save','content-save-check-outline')
use('badge','check-decagram','check-decagram-outline')
use('flag','flag','flag-outline')
use('news','newspaper-variant-outline','post-outline','file-chart-outline','note-text-outline')
use('disconnected','lan-disconnect')
use('table','table-large','table')
use('zoom','magnify-plus','magnify-plus-outline')
use('volume','volume-high')
use('mute','volume-off')
use('flask','flask-outline')
use('chain','link-variant','link')
use('brokenChain','link-variant-off','link-off')
use('mic','microphone-outline','microphone')
use('tag','tag-outline','tag-multiple-outline')
use('heart','heart-outline')
use('device','cellphone-link','cellphone-cog')
use('percent','percent')
use('bulb','lightbulb-on-outline','lightbulb-on')
use('trophy','trophy-outline')
use('expand','arrow-expand')
use('wrench','wrench')
use('userPlus','account-plus','account-plus-outline')
use('userCheck','account-check-outline','account-multiple-check')
use('boxCheck','package-variant-closed-check')
use('boxPlus','package-variant-plus')
use('clipboard','clipboard-outline','clipboard-text-clock-outline','clipboard-check-outline')
use('book','book-open-page-variant-outline','book-open-page-variant')
use('calculator','calculator','calculator-variant','calculator-variant-outline')
use('qr','qrcode-scan','qrcode')
use('key','key-variant','key-check','key-alert')
use('layers','layers-outline','palette-swatch-outline')
use('bank','bank-transfer','bank-check-outline')
use('stop','stop')
use('gift','gift-outline')
use('question','help-circle-outline','chat-question-outline')
use('laptop','laptop')
use('sun','weather-sunny','weather-sunset-up')
use('moon','weather-night','moon-waning-crescent')
use('swipe','sync','restore')
use('chat','chat-quote-outline','chat-quote','comment-processing-outline')
use('calendar','calendar-filter-outline','calendar-month-outline','calendar-text-outline')
use('clock','camera-timer','clock-alert-outline')
use('message','message-text-fast-outline','message-plus-outline')
use('cart','cart-arrow-down')
use('search','account-search-outline')
use('user','account-heart-outline','account-details-outline','badge-account-horizontal-outline','account-tie')
use('camera','camera-timer')
use('checkBox','checkbox-multiple-marked-outline')
use('ad','access-point-network')
use('filter','filter-off-outline','filter-check','filter-cog-outline')
use('bolt','auto-fix')
use('linkout','arrow-up-right')
use('printer','printer-pos')
use('storefront','store')
use('edit','file-document-edit-outline')
use('globe','earth')
use('shield','shield-outline','shield-alert','shield-account-outline')
use('robot','robot-excited-outline')
use('forward','arrow-right-bold')
use('wallet','cash-lock','credit-card-check-outline')
use('revenue','finance','chart-bell-curve-cumulative','chart-multiline','trending-neutral')
use('pin','map-marker-radius','map-marker-check-outline')
use('dashboard','apps')
use('money','currency-usd')
use('truck','truck-check-outline')
