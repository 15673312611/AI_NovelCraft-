import { createSlice, PayloadAction } from '@reduxjs/toolkit'
import { clearAdminToken, readAdminToken, writeAdminToken } from '@/services/adminSession'

interface AuthState {
  token: string | null
  user: any | null
  isAuthenticated: boolean
}

const initialState: AuthState = {
  token: readAdminToken(),
  user: null,
  isAuthenticated: !!readAdminToken(),
}

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    setCredentials: (state, action: PayloadAction<{ token: string; user: any }>) => {
      state.token = action.payload.token
      state.user = action.payload.user
      state.isAuthenticated = true
      writeAdminToken(action.payload.token)
    },
    logout: (state) => {
      state.token = null
      state.user = null
      state.isAuthenticated = false
      clearAdminToken()
    },
  },
})

export const { setCredentials, logout } = authSlice.actions
export default authSlice.reducer
