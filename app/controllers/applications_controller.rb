# Stands in for a developer-portal "register your app" flow. In a real Fleet API
# this would sit behind an authenticated dashboard; here it is a plain endpoint
# because the object under test is the OAuth and command-signing path, not portal auth.
class ApplicationsController < ApplicationController
  def create
    app, secret = Application.register!(name: params.require(:name))
    render json: { id: app.id, name: app.name, client_id: app.client_id, client_secret: secret }, status: :created
  end

  def index
    render json: Application.all.as_json(only: %i[id name client_id])
  end
end
