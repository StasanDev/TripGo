package container

func (a *App) RunHttp() error {
	return a.httpServer.ListenAndServe()
}

func (a *App) RunGrpc() error {
	return a.grpcServer.Serve(a.grpcListener)
}
