import { render } from 'preact'
import { App } from './app'
import '@fontsource/m-plus-rounded-1c/latin-400.css'
import '@fontsource/m-plus-rounded-1c/latin-700.css'
import '@fontsource/m-plus-rounded-1c/latin-800.css'
import './style.css'

render(<App />, document.getElementById('app')!)
