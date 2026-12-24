import { render } from 'preact'
import { App } from './app'
import { applyTheme, readTheme } from './theme'
import '@fontsource/hanken-grotesk/latin-400.css'
import '@fontsource/hanken-grotesk/latin-500.css'
import '@fontsource/hanken-grotesk/latin-600.css'
import './theme.css'
import './style.css'

applyTheme(readTheme())
render(<App />, document.getElementById('app')!)
