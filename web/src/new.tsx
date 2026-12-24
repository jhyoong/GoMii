import { useEffect, useState } from 'preact/hooks'
import { ApiError, createSession, getProjects, type Mode, type Projects } from './api'
import { Composer } from './composer'
import { useConflict } from './conflict'
import { Failed, Loading, ModePicker, ModelPicker } from './parts'

export function NewSession({ path, loggedOut }: { path: string; loggedOut(): void }) {
  const [data, setData] = useState<Projects>()
  const [failed, setFailed] = useState<ApiError>()
  const [model, setModel] = useState('')
  const [mode, setMode] = useState<Mode>('ask')
  const conflict = useConflict()

  useEffect(() => {
    getProjects().then((d) => {
      setData(d)
      setModel(d.projects.find((p) => p.path === path)?.defaultModel ?? '')
    }, setFailed)
  }, [path])

  if (failed) return <Failed error={failed} loggedOut={loggedOut} />
  const project = data?.projects.find((p) => p.path === path)
  if (data && !project) return <Failed error={new ApiError(404, 'This folder is not in the config.')} loggedOut={loggedOut} />

  return (
    <main class="page">
      <header>
        <a class="back" href="#/">
          Sessions
        </a>
      </header>
      {!project && <Loading />}
      {project && data && (
        <>
          <h1>New session</h1>
          <p class="soft-text">{project.path}</p>
          <ModelPicker models={project.models} value={model} change={setModel} />
          <ModePicker value={mode} yolo={data.allowYolo} change={setMode} />
          {conflict.panel}
          <Composer
            draft={'new-' + path}
            project={path}
            skills={[]}
            label="Start"
            placeholder="What should the agent do?"
            images
            send={(text, images) =>
              conflict.run(async () => {
                const { id } = await createSession({ project: path, model, mode, text, images })
                location.hash = '#/s/' + encodeURIComponent(id)
              })
            }
          />
        </>
      )}
    </main>
  )
}
