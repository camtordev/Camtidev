require "sinatra"

get "/" do
  "F-UNK home"
end

post "/notes" do
  halt 422, "title is required" if params[:title].to_s.empty?
  "saved #{params[:title]}"
end
