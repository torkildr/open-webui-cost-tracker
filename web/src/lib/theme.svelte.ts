// Reactive view of the theme class set by the script in index.html, plus the
// concrete colors the canvas-rendered charts need (ECharts cannot read CSS
// variables). Hex values are Open WebUI's oklch grays converted to sRGB.

const gray = {
	50: '#f8f8f8',
	100: '#ebebeb',
	200: '#e4e4e4',
	400: '#b4b4b4',
	500: '#9b9b9b',
	600: '#666666',
	700: '#4d4d4d',
	800: '#333333',
	850: '#262626',
	900: '#161616'
};

// Open WebUI's analytics chart palette (Tailwind 500 shades).
export const seriesColors = [
	'#3b82f6',
	'#10b981',
	'#f59e0b',
	'#ef4444',
	'#8b5cf6',
	'#ec4899',
	'#06b6d4',
	'#84cc16'
];
export const otherColor = gray[500];

export interface ChartTheme {
	dark: boolean;
	text: string;
	muted: string;
	line: string;
	tooltipBg: string;
	tooltipBorder: string;
	tooltipText: string;
}

function read(): ChartTheme {
	const dark = document.documentElement.classList.contains('dark');
	return dark
		? {
				dark,
				text: gray[200],
				muted: gray[500],
				line: gray[850],
				tooltipBg: gray[900],
				tooltipBorder: gray[800],
				tooltipText: gray[200]
			}
		: {
				dark,
				text: gray[700],
				muted: gray[400],
				line: gray[100],
				tooltipBg: '#ffffff',
				tooltipBorder: gray[100],
				tooltipText: gray[700]
			};
}

class Theme {
	current = $state<ChartTheme>(read());

	constructor() {
		new MutationObserver(() => (this.current = read())).observe(document.documentElement, {
			attributes: true,
			attributeFilter: ['class']
		});
	}
}

export const theme = new Theme();
