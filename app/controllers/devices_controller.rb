# Device enrollment. In the real system this is the moment a customer's phone
# receives its Virtual Key; here it is the moment a device gets a per-device
# secret_key that the backend and the (out-of-band) device agent both hold.
class DevicesController < ApplicationController
  def create
    device = Device.create!(name: params.require(:name))
    render json: { id: device.id, external_id: device.external_id, secret_key: device.secret_key }, status: :created
  end

  def index
    render json: Device.all.as_json(only: %i[id name external_id last_issued_counter])
  end
end
