import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

interface MockAxiosInstance extends Mock {
  post: Mock
  interceptors: {
    request: {
      use: Mock
    }
    response: {
      use: Mock
    }
  }
}

const axiosMock = vi.hoisted(() => ({
  create: vi.fn(),
  instance: undefined as unknown as MockAxiosInstance,
  onRequestFulfilled: undefined as unknown as (config: unknown) => unknown,
  onFulfilled: undefined as unknown as (response: unknown) => unknown,
  onRejected: undefined as unknown as (error: unknown) => Promise<unknown>,
}))

vi.mock('axios', () => ({
  default: {
    create: axiosMock.create,
  },
}))

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

async function importFreshClient() {
  vi.resetModules()
  axiosMock.instance = Object.assign(vi.fn(), {
    post: vi.fn(),
    interceptors: {
      request: {
        use: vi.fn((fulfilled) => {
          axiosMock.onRequestFulfilled = fulfilled
        }),
      },
      response: {
        use: vi.fn((fulfilled, rejected) => {
          axiosMock.onFulfilled = fulfilled
          axiosMock.onRejected = rejected
        }),
      },
    },
  }) as MockAxiosInstance
  axiosMock.create.mockReturnValue(axiosMock.instance)
  return import('../client')
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('api client', () => {
  it('creates the axios instance with exact base options and registers interceptors', async () => {
    const module = await importFreshClient()

    expect(module.api).toBe(axiosMock.instance)
    expect(axiosMock.create).toHaveBeenCalledTimes(1)
    expect(axiosMock.create).toHaveBeenCalledWith({ baseURL: '/v1' })
    expect(axiosMock.instance.interceptors.request.use).toHaveBeenCalledTimes(1)
    expect(axiosMock.instance.interceptors.response.use).toHaveBeenCalledTimes(1)
  })

  it('returns successful responses unchanged through the interceptor', async () => {
    await importFreshClient()
    const response = { status: 200, data: { ok: true } }

    expect(axiosMock.onFulfilled(response)).toBe(response)
  })

  it('refreshes once and retries the original request after a protected 401', async () => {
    await importFreshClient()
    const retryResponse = { status: 200, data: { ok: true } }
    axiosMock.instance.post.mockResolvedValue({
      status: 200,
      data: { access_token: 'new-token', expires_at: 999 },
    })
    axiosMock.instance.mockResolvedValue(retryResponse)

    const original = { url: '/users/me', method: 'get', headers: {} }
    await expect(axiosMock.onRejected({ response: { status: 401 }, config: original })).resolves.toBe(
      retryResponse,
    )

    expect(original).toHaveProperty('_retry', true)
    expect(original.headers).toHaveProperty('Authorization', 'Bearer new-token')
    expect(axiosMock.instance.post).toHaveBeenCalledTimes(1)
    expect(axiosMock.instance.post).toHaveBeenCalledWith('/auth/refresh')
    expect(axiosMock.instance).toHaveBeenCalledTimes(1)
    expect(axiosMock.instance).toHaveBeenCalledWith(original)
  })

  it('does not refresh login logout setup or refresh 401 responses', async () => {
    await importFreshClient()

    for (const url of ['/auth/login', '/auth/logout', '/setup/admin', '/setup/status', '/auth/refresh']) {
      const error = { response: { status: 401 }, config: { url } }
      await expect(axiosMock.onRejected(error)).rejects.toBe(error)
    }

    expect(axiosMock.instance.post).not.toHaveBeenCalled()
    expect(axiosMock.instance).not.toHaveBeenCalled()
  })

  it('does not refresh non-401 responses or requests already retried', async () => {
    await importFreshClient()
    const forbidden = { response: { status: 403 }, config: { url: '/users/me' } }
    const retried = { response: { status: 401 }, config: { url: '/users/me', _retry: true } }

    await expect(axiosMock.onRejected(forbidden)).rejects.toBe(forbidden)
    await expect(axiosMock.onRejected(retried)).rejects.toBe(retried)
    expect(axiosMock.instance.post).not.toHaveBeenCalled()
    expect(axiosMock.instance).not.toHaveBeenCalled()
  })

  it('coalesces concurrent 401 refresh attempts into one refresh request', async () => {
    await importFreshClient()
    const refresh = deferred<{ data: { access_token: string; expires_at: number } }>()
    axiosMock.instance.post.mockReturnValue(refresh.promise)
    axiosMock.instance.mockResolvedValue({ status: 200, data: { ok: true } })

    const first = { url: '/users/me', method: 'get', headers: {} }
    const second = { url: '/admin/users', method: 'get', headers: {} }
    const firstRetry = axiosMock.onRejected({ response: { status: 401 }, config: first })
    const secondRetry = axiosMock.onRejected({ response: { status: 401 }, config: second })

    expect(axiosMock.instance.post).toHaveBeenCalledTimes(1)
    expect(axiosMock.instance.post).toHaveBeenCalledWith('/auth/refresh')

    refresh.resolve({ data: { access_token: 'new-token', expires_at: 999 } })
    await expect(firstRetry).resolves.toEqual({ status: 200, data: { ok: true } })
    await expect(secondRetry).resolves.toEqual({ status: 200, data: { ok: true } })
    expect(axiosMock.instance).toHaveBeenCalledTimes(2)
  })
})
